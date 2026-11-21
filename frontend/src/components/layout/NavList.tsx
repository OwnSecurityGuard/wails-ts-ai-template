import { useTranslation } from "react-i18next";
import { NavLink, useLocation } from "react-router-dom";

import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from "@/components/ui/sidebar";
import { activeView, routeViews } from "@/routes";

export function NavList() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const current = activeView(pathname);

  return (
    <SidebarMenu>
      {routeViews.map((view) => (
        <SidebarMenuItem key={view.path}>
          {/* Base UI 用 render 换元素，不是 Radix 的 asChild（§0.8 B）。
              isActive 由 SidebarMenuButton 自己消费成 data-active，样式靠它。 */}
          <SidebarMenuButton
            isActive={current?.path === view.path}
            tooltip={t(view.labelKey)}
            render={<NavLink to={view.path} />}
          >
            <view.icon />
            <span>{t(view.labelKey)}</span>
          </SidebarMenuButton>
        </SidebarMenuItem>
      ))}
    </SidebarMenu>
  );
}
