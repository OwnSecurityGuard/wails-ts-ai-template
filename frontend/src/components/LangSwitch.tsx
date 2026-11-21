import { Languages } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { applyLanguage, SUPPORTED_LANGS } from "@/i18n";
import { setLanguage } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

// 选项名用各自语言写死（简体中文 / English），不进 locale 文件：
// 切错了语言时，这个控件正是唯一还能看懂的东西。
const LABELS: Record<string, string> = { "zh-CN": "简体中文", "en-US": "English" };

export function LangSwitch() {
  const { i18n } = useTranslation();

  async function pick(code: string) {
    try {
      await setLanguage(code); // 落库：下次启动仍是这个语言
      await applyLanguage(code); // 当前会话立刻生效
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="icon-sm" aria-label="语言 / Language" />}>
        <Languages />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup value={i18n.language} onValueChange={(value: string) => void pick(value)}>
          {SUPPORTED_LANGS.map((code) => (
            <DropdownMenuRadioItem key={code} value={code}>
              {LABELS[code]}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
