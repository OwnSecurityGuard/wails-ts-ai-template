import { Moon, Sun } from "lucide-react";
import { useTheme } from "next-themes";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

export function ThemeToggle() {
  const { t } = useTranslation();
  // theme（用户选择，可能是 "system"）与 resolvedTheme（实际生效的明/暗）是两件事。
  // radio 的 value 必须是 theme，否则"跟随系统"会显示成"浅色"，用户看不出自己选的是跟随。
  const { theme, setTheme } = useTheme();

  const options = [
    { value: "light", label: t("common:themeLight") },
    { value: "dark", label: t("common:themeDark") },
    { value: "system", label: t("common:themeSystem") },
  ];

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="icon-sm" aria-label={t("common:theme")} />}>
        {/* 图标对调（浅色时显月亮）比写死一个太阳信息量大：一眼能看出当前是明还是暗。 */}
        <Sun className="hidden size-4 dark:block" />
        <Moon className="size-4 dark:hidden" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup value={theme ?? "system"} onValueChange={(value: string) => setTheme(value)}>
          {options.map((option) => (
            <DropdownMenuRadioItem key={option.value} value={option.value}>
              {option.label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
