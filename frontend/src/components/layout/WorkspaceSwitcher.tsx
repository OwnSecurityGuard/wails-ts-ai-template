import { FolderKanban, Plus, Settings2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import {
  createWorkspace,
  listWorkspaces,
  pickWorkspaceDirectory,
  setCurrentWorkspace,
} from "@/lib/api";
import type { Workspace } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { useUI } from "@/lib/ui-store";
import { DEFAULT_WORKSPACE_ID } from "@/lib/workspace-id";

// 工作区入口（侧栏顶部）：显示当前工作区，下拉切到别的工作区。
// 切换走 SetCurrent + UI store，聊天/数据/首页同时换口径；不是"开窗"。
// 新建弹 Dialog：填名字 + 用 Wails 原生文件夹选择器挑目录。
export function WorkspaceSwitcher() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { state: ui, dispatch } = useUI();
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [dir, setDir] = useState("");

  const refresh = useCallback(async () => {
    try {
      setWorkspaces(await listWorkspaces());
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const current = workspaces.find((w) => w.id === ui.workspaceId);
  const label = current
    ? current.id === DEFAULT_WORKSPACE_ID
      ? t("workspace:defaultName")
      : current.name
    : t("workspace:switcher");

  async function pick() {
    try {
      const path = await pickWorkspaceDirectory();
      if (path) setDir(path); // 空串 = 用户点了取消，保留原选择
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function create() {
    const trimmed = name.trim();
    if (!trimmed || !dir) return;
    try {
      const ws = await createWorkspace(trimmed, dir);
      dispatch({ type: "workspace/set", id: ws.id });
      setName("");
      setDir("");
      setCreating(false);
      await refresh();
      toast.success(t("workspace:created"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function switchTo(id: number) {
    if (id === ui.workspaceId) return;
    try {
      await setCurrentWorkspace(id);
      dispatch({ type: "workspace/set", id });
      toast.success(t("workspace:switched"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <>
      <DropdownMenu
        onOpenChange={(next: boolean) => {
          if (next) void refresh();
        }}
      >
        <DropdownMenuTrigger
          render={
            <Button
              variant="outline"
              size="sm"
              className="w-full justify-start group-data-[collapsible=icon]:w-auto"
              aria-label={t("workspace:switcher")}
              title={label}
            />
          }
        >
          <FolderKanban />
          <span className="min-w-0 flex-1 truncate group-data-[collapsible=icon]:hidden">{label}</span>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-64">
          <DropdownMenuGroup>
            <DropdownMenuLabel>{t("workspace:switcher")}</DropdownMenuLabel>
            <DropdownMenuRadioGroup
              value={String(ui.workspaceId)}
              onValueChange={(v: string) => void switchTo(Number(v))}
            >
              {workspaces.map((ws) => (
                <DropdownMenuRadioItem key={ws.id} value={String(ws.id)}>
                  <FolderKanban />
                  <span className="min-w-0 flex-1 truncate">
                    {ws.id === DEFAULT_WORKSPACE_ID ? t("workspace:defaultName") : ws.name}
                  </span>
                </DropdownMenuRadioItem>
              ))}
            </DropdownMenuRadioGroup>
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={() => setCreating(true)}>
            <Plus />
            {t("workspace:create")}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={() => navigate("/workspaces")}>
            <Settings2 />
            {t("workspace:manage")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      {/* 新建用 Dialog 而不是菜单内联输入：Base UI 的菜单项点击后即关闭，
          内联输入框拿不到焦点。Dialog 是独立层，输入与回车都稳定。 */}
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent closeLabel={t("common:close")}>
          <DialogHeader>
            <DialogTitle>{t("workspace:create")}</DialogTitle>
            <DialogDescription>{t("workspace:createHint")}</DialogDescription>
          </DialogHeader>
          <Input
            value={name}
            placeholder={t("workspace:newPlaceholder")}
            onChange={(e) => setName(e.target.value)}
          />
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <Button variant="outline" size="sm" onClick={() => void pick()}>
                <FolderKanban />
                {t("workspace:pickDirectory")}
              </Button>
              {dir ? <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground" title={dir}>{dir}</span> : null}
            </div>
            {!dir ? <p className="text-xs text-muted-foreground">{t("workspace:pickDirectoryHint")}</p> : null}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreating(false)}>
              {t("workspace:cancel")}
            </Button>
            <Button disabled={!name.trim() || !dir} onClick={() => void create()}>
              {t("workspace:create")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
