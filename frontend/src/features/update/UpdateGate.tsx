import { useEffect, useState, type ReactNode } from "react";

import { checkUpdate, type UpdateStatus } from "@/lib/api";
import { ForceUpdatePage } from "./ForceUpdatePage";

// 启动门禁：主界面只有在策略不拦的情况下才挂载。
// initialStatus 由 bootstrap 与语言设置并行拿到（来自 Go 的本地缓存，无网络），
// 所以强制更新的用户第一帧看到的就是更新页，不会闪一下主界面。
export function UpdateGate({ initialStatus, children }: { initialStatus: UpdateStatus | null; children: ReactNode }) {
  const [status, setStatus] = useState<UpdateStatus | null>(initialStatus);

  useEffect(() => {
    let alive = true;
    // 后台补一次远端检查：缓存说可选、服务器刚把最低支持版本提高时，
    // 这里会把界面切到强制更新。失败时 Go 侧已回落到缓存，不需要前端处理。
    void checkUpdate().then((next) => {
      if (alive) setStatus(next);
    }).catch(() => {
      // 状态快照取不到时保持 initialStatus，不阻塞渲染。
    });
    return () => { alive = false; };
  }, []);

  // Status 还没回来时不渲染主界面，避免 required 用户在第一帧瞥见它。
  if (status === null) {
    return <div className="min-h-screen bg-background" />;
  }
  if (status.level === "required") {
    return <ForceUpdatePage status={status} />;
  }
  return <>{children}</>;
}
