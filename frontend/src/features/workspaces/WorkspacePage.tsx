import { Copy, FolderKanban, FolderOpen, Plus, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  deleteWorkspace,
  deleteWorkspaceSkill,
  getWorkspaceMemory,
  listWorkspaceSkills,
  pickWorkspaceDirectory,
  renameWorkspace,
  saveWorkspaceSkill,
  setWorkspaceDir,
  setWorkspaceMemory,
  workspaceDir,
} from "@/lib/api";
import type { WorkspaceSkill } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { useUI } from "@/lib/ui-store";
import { DEFAULT_WORKSPACE_ID } from "@/lib/workspace-id";

// 内置工具的显示名走 i18n：i18n 资源是扁平的（locale parity 测试只收字符串值）。
const TOOL_LABELS: Record<string, string> = {
  query_items: "workspace:toolQueryItems",
  current_time: "workspace:toolCurrentTime",
  workspace_files: "workspace:toolWorkspaceFiles",
  workspace_write: "workspace:toolWorkspaceWrite",
};

// 当前工作区的设置页：记忆、工具/技能、专属目录、改名与删除。
// 工作区列表与新建在侧栏顶部的工作区入口；这一页只管当前区的配置。
export function WorkspacePage() {
  const { t } = useTranslation();
  const { state: ui, dispatch } = useUI();
  const workspaceId = ui.workspaceId;
  const [name, setName] = useState("");
  const [memory, setMemory] = useState("");
  const [skills, setSkills] = useState<WorkspaceSkill[]>([]);
  const [skillName, setSkillName] = useState("");
  const [skillContent, setSkillContent] = useState("");
  const [dir, setDir] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [renaming, setRenaming] = useState(false);

  const refresh = useCallback(async (id: number) => {
    try {
      const [m, s, d] = await Promise.all([getWorkspaceMemory(id), listWorkspaceSkills(id), workspaceDir(id)]);
      setMemory(m);
      setSkills(s);
      setDir(d);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    void refresh(workspaceId);
  }, [workspaceId, refresh]);

  const isDefault = workspaceId === DEFAULT_WORKSPACE_ID;

  async function confirmRename() {
    if (!name.trim()) return;
    try {
      await renameWorkspace(workspaceId, name.trim());
      setRenaming(false);
      toast.success(t("workspace:saved"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function removeWorkspace() {
    try {
      await deleteWorkspace(workspaceId);
      setConfirmDelete(false);
      // 当前工作区被删：回落到默认工作区（存量数据所在），其它页面跟着重载。
      dispatch({ type: "workspace/set", id: DEFAULT_WORKSPACE_ID });
      toast.success(t("workspace:deleted"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function saveMemory() {
    try {
      await setWorkspaceMemory(workspaceId, memory);
      toast.success(t("workspace:saved"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function toggleTool(skill: WorkspaceSkill) {
    try {
      await saveWorkspaceSkill({ ...skill, enabled: !skill.enabled });
      await refresh(workspaceId);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function addInstruction() {
    if (!skillName.trim() || !skillContent.trim()) return;
    try {
      await saveWorkspaceSkill({
        id: 0,
        workspaceId,
        kind: "instruction",
        name: skillName.trim(),
        description: "",
        content: skillContent.trim(),
        enabled: true,
        createdAt: "",
        updatedAt: "",
      });
      setSkillName("");
      setSkillContent("");
      await refresh(workspaceId);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function removeSkill(id: number) {
    try {
      await deleteWorkspaceSkill(id);
      await refresh(workspaceId);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function copyDir() {
    try {
      await navigator.clipboard.writeText(dir);
      toast.success(t("workspace:copied"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function changeDir() {
    try {
      const path = await pickWorkspaceDirectory();
      if (!path) return; // 取消
      await setWorkspaceDir(workspaceId, path);
      setDir(path);
      toast.success(t("workspace:saved"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const tools = skills.filter((s) => s.kind === "tool");
  const instructions = skills.filter((s) => s.kind === "instruction");

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-4">
      <div>
        <h1 className="text-xl font-semibold">{t("workspace:title")}</h1>
        <p className="text-sm text-muted-foreground">{t("workspace:description")}</p>
      </div>

      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-2 space-y-0">
          <div className="min-w-0">
            <CardTitle className="flex items-center gap-2 text-base">
              <FolderKanban className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              <span className="truncate">
                {isDefault ? t("workspace:defaultName") : t("workspace:thisWorkspace")}
              </span>
              <Badge variant="secondary">{t("workspace:current")}</Badge>
            </CardTitle>
            <CardDescription className="text-xs">{t("workspace:detailHint")}</CardDescription>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <Button
              size="xs"
              variant="ghost"
              disabled={isDefault}
              title={isDefault ? t("workspace:defaultImmutable") : undefined}
              onClick={() => {
                setName("");
                setRenaming(true);
              }}
            >
              {t("workspace:rename")}
            </Button>
            <Button
              size="icon-xs"
              variant="ghost"
              aria-label={t("workspace:delete")}
              disabled={isDefault}
              title={isDefault ? t("workspace:defaultImmutable") : undefined}
              onClick={() => setConfirmDelete(true)}
            >
              <Trash2 />
            </Button>
          </div>
        </CardHeader>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader className="pb-3">
            <CardTitle className="text-sm">{t("workspace:memoryTitle")}</CardTitle>
            <CardDescription className="text-xs">{t("workspace:memoryHint")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-2">
            <Textarea rows={8} value={memory} onChange={(e) => setMemory(e.target.value)} />
            <Button size="sm" onClick={() => void saveMemory()}>
              {t("workspace:save")}
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-3">
            <CardTitle className="text-sm">{t("workspace:skillsTitle")}</CardTitle>
            <CardDescription className="text-xs">{t("workspace:skillsHint")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <ul className="space-y-1">
              {tools.map((skill) => (
                <li key={skill.id} className="flex items-center gap-2 rounded-md border px-2 py-1.5 text-sm">
                  <span className="flex-1">{t(TOOL_LABELS[skill.name] ?? skill.name, { defaultValue: skill.name })}</span>
                  <label className="flex items-center gap-1 text-xs text-muted-foreground">
                    <input
                      type="checkbox"
                      checked={skill.enabled}
                      onChange={() => void toggleTool(skill)}
                      aria-label={skill.name}
                    />
                    {t("workspace:enabled")}
                  </label>
                </li>
              ))}
              {instructions.map((skill) => (
                <li key={skill.id} className="flex items-start gap-2 rounded-md border px-2 py-1.5 text-sm">
                  <span className="min-w-0 flex-1">
                    <span className="font-medium">{skill.name}</span>
                    <span className="block whitespace-pre-wrap break-words text-xs text-muted-foreground">
                      {skill.content}
                    </span>
                  </span>
                  <label className="flex items-center gap-1 text-xs text-muted-foreground">
                    <input
                      type="checkbox"
                      checked={skill.enabled}
                      onChange={() => void toggleTool(skill)}
                      aria-label={skill.name}
                    />
                    {t("workspace:enabled")}
                  </label>
                  <Button size="icon-xs" variant="ghost" aria-label={t("workspace:deleteSkill")} onClick={() => void removeSkill(skill.id)}>
                    <Trash2 />
                  </Button>
                </li>
              ))}
            </ul>
            <div className="space-y-2 border-t pt-2">
              <Input
                className="h-8"
                value={skillName}
                placeholder={t("workspace:skillNamePlaceholder")}
                onChange={(e) => setSkillName(e.target.value)}
              />
              <Textarea
                rows={2}
                value={skillContent}
                placeholder={t("workspace:skillContentPlaceholder")}
                onChange={(e) => setSkillContent(e.target.value)}
              />
              <Button
                size="sm"
                disabled={!skillName.trim() || !skillContent.trim()}
                onClick={() => void addInstruction()}
              >
                <Plus />
                {t("workspace:addSkill")}
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>

      {dir ? (
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm">{t("workspace:directoryTitle")}</CardTitle>
            <CardDescription className="text-xs">{t("workspace:directoryHint")}</CardDescription>
          </CardHeader>
          <CardContent className="flex items-center gap-2">
            <FolderOpen className="size-4 shrink-0 text-muted-foreground" />
            <code className="min-w-0 flex-1 truncate text-xs" title={dir}>{dir}</code>
            <Button size="xs" variant="ghost" onClick={() => void changeDir()}>
              <FolderOpen />
              {t("workspace:changeDirectory")}
            </Button>
            <Button size="xs" variant="ghost" onClick={() => void copyDir()}>
              <Copy />
              {t("workspace:copy")}
            </Button>
          </CardContent>
        </Card>
      ) : null}

      <Dialog open={renaming} onOpenChange={(next: boolean) => setRenaming(next)}>
        <DialogContent closeLabel={t("common:close")}>
          <DialogHeader>
            <DialogTitle>{t("workspace:renameTitle")}</DialogTitle>
          </DialogHeader>
          <Input autoFocus value={name} onChange={(e) => setName(e.target.value)} />
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenaming(false)}>
              {t("workspace:cancel")}
            </Button>
            <Button onClick={() => void confirmRename()} disabled={!name.trim()}>
              {t("workspace:save")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={confirmDelete} onOpenChange={(next: boolean) => setConfirmDelete(next)}>
        <DialogContent closeLabel={t("common:close")}>
          <DialogHeader>
            <DialogTitle>{t("workspace:deleteTitle")}</DialogTitle>
            <DialogDescription>{t("workspace:deleteHint")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmDelete(false)}>
              {t("workspace:cancel")}
            </Button>
            <Button variant="destructive" onClick={() => void removeWorkspace()}>
              {t("workspace:confirmDelete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
