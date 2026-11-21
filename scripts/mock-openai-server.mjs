// 本地 OpenAI 兼容端点：让"流式 / 工具调用 / 取消"三条链路在没有真实凭据的机器上也能验收（勘误 E10）。
// 用法：node scripts/mock-openai-server.mjs [port]                     默认 8791
//      MOCK_CHUNK_DELAY_MS=400 node scripts/mock-openai-server.mjs     每帧之间睡 400ms，给"点停止"留手速
import http from "node:http";

const port = Number(process.argv[2] || 8791);
const chunkDelayMs = Number(process.env.MOCK_CHUNK_DELAY_MS || 0);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// 调哪个工具由"最后一句用户话"决定，规则写死——验收清单才能写成"输入 X 就看到 Y"。
// 实测（§0.9 E33）：原计划的关键词表（库存|商品|价格|查询）不含商品名本身，
// 而验收要打的恰恰是一个裸商品名"苹果"——照原文写，query_items 永远不被触发，
// Step 2 的第 1 条 curl 和 Step 3 的第 4 步当场对不上 Expected。
// 所以把方向反过来：默认就是查商品（name 取整句，query_items 是子串匹配，
// 打"苹果"就查苹果、打"查询苹果"只会 matched:0），只有两类话不查——
// 时间词走 current_time，纯流式（取消演示要它，README 用的句子是"随便说说"）靠否定词触发。
// 两条路径仍能各用一句话触发，不改代码就覆盖得到。
function pickTool(text) {
  if (/时间|几点/.test(text)) return { name: "current_time", args: "{}" };
  if (/随便说说|闲聊|别查|不要查|不用查/.test(text)) return null;
  return { name: "query_items", args: JSON.stringify({ name: text.trim(), limit: 5 }) };
}

function lastUserText(messages) {
  for (let i = messages.length - 1; i >= 0; i--) {
    if (messages[i].role === "user") return String(messages[i].content ?? "");
  }
  return "";
}

// 第二轮（history 里出现 role=tool）把工具结果原样回显：界面上看得见"真的查到了库里的行"，
// 而不是背好的一句话。mock 不加工它，截断只为别刷屏。
function toolEcho(messages) {
  for (let i = messages.length - 1; i >= 0; i--) {
    if (messages[i].role === "tool") {
      const raw = String(messages[i].content ?? "");
      return `工具返回：${raw.slice(0, 240)}。以上是 mock 端点把上一轮工具结果逐帧发回的原文。`;
    }
  }
  return "（mock 没找到工具结果）";
}

const plainAnswer =
  "这是一段来自本地 mock 的回答。端点没有真的推理，只把固定的话切成小块逐帧发回——" +
  "它的用处是让流式渲染、工具芯片和取消在没有任何凭据的机器上都能验收。";

function sse(res, payload) {
  res.write(`data: ${JSON.stringify(payload)}\n\n`);
}

const server = http.createServer(async (req, res) => {
  if (!req.url.endsWith("/chat/completions")) {
    res.writeHead(404, { "content-type": "application/json" }).end("{}");
    return;
  }
  let body = "";
  req.on("data", (c) => (body += c));
  await new Promise((resolve) => req.on("end", resolve));

  const req0 = JSON.parse(body || "{}");
  const msgs = req0.messages || [];
  const sawTool = msgs.some((m) => m.role === "tool");
  const tool = sawTool ? null : pickTool(lastUserText(msgs));
  const model = req0.model || "mock";
  // 这行日志就是"跑了两轮"的证据：验收时肉眼看到 round=1 → round=2。
  console.log(`[mock] stream=${!!req0.stream} round=${sawTool ? 2 : 1} tool=${tool ? tool.name : "-"} msgs=${msgs.length}`);

  // 非流式分支：应用走不到它（Runner 用 EnableStreaming）。留着只为 Step 2 的 curl 一眼看清工具调用的形状。
  if (!req0.stream) {
    const message = tool
      ? {
          role: "assistant",
          content: "",
          tool_calls: [{ id: "call-1", type: "function", function: { name: tool.name, arguments: tool.args } }],
        }
      : { role: "assistant", content: sawTool ? toolEcho(msgs) : plainAnswer };
    res
      .writeHead(200, { "content-type": "application/json" })
      .end(
        JSON.stringify({
          id: "cmpl-mock",
          object: "chat.completion",
          model,
          choices: [{ index: 0, message, finish_reason: tool ? "tool_calls" : "stop" }],
        })
      );
    return;
  }

  res.writeHead(200, {
    "content-type": "text/event-stream",
    "cache-control": "no-cache",
    connection: "keep-alive",
  });
  const head = { id: "chatcmpl-mock", object: "chat.completion.chunk", model, created: 1 };
  const reply = tool ? "" : sawTool ? toolEcho(msgs) : plainAnswer;
  if (tool) {
    // 真实模型把 tool_calls 拆成多帧发：先 name，再 arguments（§0.8 D 实测）。
    sse(res, {
      ...head,
      choices: [
        {
          index: 0,
          delta: { tool_calls: [{ index: 0, id: "call-1", type: "function", function: { name: tool.name, arguments: "" } }] },
          finish_reason: null,
        },
      ],
    });
    sse(res, {
      ...head,
      choices: [
        { index: 0, delta: { tool_calls: [{ index: 0, function: { arguments: tool.args } }] }, finish_reason: null },
      ],
    });
    sse(res, { ...head, choices: [{ index: 0, delta: {}, finish_reason: "tool_calls" }] });
  } else {
    const text = reply;
    for (const piece of text.match(/.{1,6}/gu) || []) {
      sse(res, { ...head, choices: [{ index: 0, delta: { content: piece }, finish_reason: null }] });
      if (chunkDelayMs) await sleep(chunkDelayMs);
    }
    sse(res, { ...head, choices: [{ index: 0, delta: {}, finish_reason: "stop" }] });
  }
  // 末尾补一帧 usage：真实端点在 stream_options.include_usage 打开时就是这么发的
  // （choices 为空，只有 usage）。少了这一帧，trace 抽屉里的 token 行永远不出现，
  // 手测时会误判成"采集没取到 token"。数字按 4 字符≈1 token 粗算，只为看出这条路通没通。
  const promptChars = msgs.reduce((n, m) => n + String(m.content ?? "").length, 0);
  const completion = tool ? tool.args : reply;
  const promptTokens = Math.max(1, Math.ceil(promptChars / 4));
  const completionTokens = Math.max(1, Math.ceil(completion.length / 4));
  sse(res, {
    ...head,
    choices: [],
    usage: { prompt_tokens: promptTokens, completion_tokens: completionTokens, total_tokens: promptTokens + completionTokens },
  });
  res.write("data: [DONE]\n\n");
  res.end();
});

server.listen(port, "127.0.0.1", () => console.log(`mock openai on http://127.0.0.1:${port}/v1`));
