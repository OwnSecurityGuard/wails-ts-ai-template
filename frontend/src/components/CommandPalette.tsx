import { Languages, Moon, Plus } from "lucide-react";
import { useTheme } from "next-themes";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";

import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { applyLanguage } from "@/i18n";
import { setLanguage } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { useUI } from "@/lib/ui-store";
import { routeViews } from "@/routes";

export function CommandPalette() {
  const { t, i18n } = useTranslation();
  const { theme, setTheme } = useTheme();
  const navigate = useNavigate();
  const { state, dispatch } = useUI();

  function close() {
    dispatch({ type: "palette/close" });
  }

  function cycleTheme() {
    const order = ["light", "dark", "system"];
    const index = order.indexOf(theme ?? "system");
    setTheme(order[(index + 1) % order.length]);
    close();
  }

  async function toggleLang() {
    const next = i18n.language === "zh-CN" ? "en-US" : "zh-CN";
    try {
      await setLanguage(next);
      await applyLanguage(next);
    } catch (err) {
      toast.error(errorMessage(err));
    }
    close();
  }

  return (
    <CommandDialog
      open={state.paletteOpen}
      onOpenChange={(open: boolean) => {
        if (!open) close();
      }}
      title={t("common:paletteOpen")}
      description={t("common:palettePlaceholder")}
    >
      {/* cmdk 的 context 由 Command root 提供：少了这层，Input/List 拿不到 state.subscribe。 */}
      <Command>
        <CommandInput placeholder={t("common:palettePlaceholder")} />
        <CommandList>
          <CommandEmpty>{t("common:paletteEmpty")}</CommandEmpty>
          <CommandGroup heading={t("common:palettePages")}>
            {routeViews.map((view) => (
              <CommandItem
                key={view.path}
                value={t(view.labelKey)}
                keywords={view.keywords}
                onSelect={() => {
                  void navigate(view.path);
                  close();
                }}
              >
                <view.icon />
                {t(view.labelKey)}
              </CommandItem>
            ))}
          </CommandGroup>
          <CommandGroup heading={t("common:paletteActions")}>
            <CommandItem
              value={t("common:paletteNewSession")}
              keywords={["new session", "新建会话", "chat"]}
              onSelect={() => {
                dispatch({ type: "chat/request-create" });
                void navigate("/chat");
                close();
              }}
            >
              <Plus />
              {t("common:paletteNewSession")}
            </CommandItem>
            <CommandItem value={t("common:paletteToggleTheme")}
              keywords={["theme", "dark", "light", "主题"]} onSelect={cycleTheme}>
              <Moon />
              {t("common:paletteToggleTheme")}
            </CommandItem>
            <CommandItem value={t("common:paletteToggleLang")}
              keywords={["language", "lang", "i18n", "语言"]} onSelect={() => void toggleLang()}>
              <Languages />
              {t("common:paletteToggleLang")}
            </CommandItem>
          </CommandGroup>
        </CommandList>
        <p className="border-t px-3 py-2 text-xs text-muted-foreground">{t("common:paletteHint")}</p>
      </Command>
    </CommandDialog>
  );
}
