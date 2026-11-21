package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"

	"{{.ModulePath}}/internal/apperr"
)

// 缺 baseUrl / model 一律挡成 validation.failed：设置页留空是真实场景，
// 让它去撞 openai 客户端的构造错误只会得到一句没有码的英文。
func TestNewOpenAIModelRequiresEndpointAndModel(t *testing.T) {
	cases := []struct {
		name string
		cfg  ModelConfig
	}{
		{"空 baseUrl", ModelConfig{Model: "gpt-4o-mini", APIKey: "k"}},
		{"空 model", ModelConfig{BaseURL: "https://api.openai.com/v1", APIKey: "k"}},
	}
	for _, c := range cases {
		_, err := NewOpenAIModel(context.Background(), c.cfg)
		if apperr.Code(err) != apperr.ValidationFailed {
			t.Errorf("%s: 码 = %q, want %q", c.name, apperr.Code(err), apperr.ValidationFailed)
		}
	}
}

// 构造客户端不联网，所以这条测试离线也过——这是实测出来的性质，不是假设：
// 探针第一版拿 openai.NewChatModel 当"服务端是否活着"的探活，结果对
// 一个没人监听的端口也返回成功（§0.8 D 末条，假阳性）。
// 这里反过来用这个性质：BaseURL 指向 127.0.0.1:1，构造仍应成功，且拿到的
// 实例满足 model.ToolCallingChatModel（能被塞进 ChatModelAgentConfig.Model）。
func TestNewOpenAIModelConstructsOffline(t *testing.T) {
	cm, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL:     "http://127.0.0.1:1/v1",
		Model:       "mock",
		APIKey:      "mock",
		Temperature: 0.7,
		Timeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("离线构造想要成功，得到 %v", err)
	}
	if cm == nil {
		t.Fatal("返回 nil 模型")
	}
}

// Temperature 在 openai.ChatModelConfig 里是 *float32（实测字段类型）。
// 工厂入参用 float64 是因为设置页那条链是 float64（AIConfig.Temperature），
// 转换只准发生在这一处——多一处就多一次精度口径分叉。
//
// 注意上面那两行是为什么存在这个转换，不是这条测试测的东西：构造客户端不联网，
// 所以拿它测不出 temperature 到底有没有发出去（实测删掉 model.go 里的
// `Temperature: &temp`，本文件其他测试一律不变红）。真正钉住这个指针的是下面那条。
func TestTemperatureZeroValueIsPassedExplicitly(t *testing.T) {
	cm, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL: "http://127.0.0.1:1/v1", Model: "mock", APIKey: "mock", Temperature: 0,
	})
	if err != nil || cm == nil {
		t.Fatalf("temperature=0 是合法输入（区间 [0,2] 的下界），得到 %v", err)
	}
}

// 空凭据单独一条码（ai.key_missing），前端才知道该提示"没配凭据"而不是"模型调用失败"。
// 这条不能并进上面那个表驱动用例：实测删掉 model.go 里的 APIKey 分支，
// 表驱动的 case 全都先撞在 ValidationFailed 上，测试照绿——这个分支本来零覆盖。
func TestNewOpenAIModelRequiresCredential(t *testing.T) {
	_, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL: "http://127.0.0.1:1/v1", Model: "mock", APIKey: "",
	})
	if apperr.Code(err) != apperr.AIKeyMissing {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.AIKeyMissing)
	}
}

// 这条才是 `Temperature: &temp`（指针，不是裸 float64）的真正出处：
// 指向本地 mock 服务发一次非流式请求，只看请求体。temperature 是 0，
// 一旦实现写成"0 就不传"或用 omitempty 的裸 float32，字段会整个消失，
// 服务端拿自己的默认值——用户把温度拉到 0 却静默失效。
// 响应回一个合法的 chat.completion，免得客户端重试把这条测试变成网络竞速。
func TestZeroTemperatureReachesTheRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-mock","object":"chat.completion","model":"mock",` +
			`"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()

	cm, err := NewOpenAIModel(context.Background(), ModelConfig{
		BaseURL: srv.URL, Model: "mock", APIKey: "mock", Temperature: 0,
	})
	if err != nil {
		t.Fatalf("构造: %v", err)
	}
	if _, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")}); err != nil {
		t.Fatalf("请求没发出去，测不到请求体: %v", err)
	}
	v, ok := got["temperature"]
	if !ok {
		t.Fatal("请求体里没有 temperature：0 值被丢了，指针转换没生效")
	}
	if f, _ := v.(float64); f != 0 {
		t.Errorf("temperature = %v, want 0", v)
	}
}
