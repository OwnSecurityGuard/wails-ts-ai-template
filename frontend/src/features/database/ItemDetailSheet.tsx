import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type { DemoItem } from "@/lib/api";
import { formatCount, formatDateTime, formatMoney } from "@/lib/format";

export function ItemDetailSheet({
  item,
  onClose,
  onEdit,
  onDelete,
}: {
  item: DemoItem | null;
  onClose: () => void;
  onEdit: (id: number) => void;
  onDelete: (id: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <Sheet
      open={item !== null}
      onOpenChange={(open: boolean) => {
        if (!open) onClose();
      }}
    >
      <SheetContent side="right" closeLabel={t("common:close")}>
        <SheetHeader>
          <SheetTitle>{t("demo:detailTitle")}</SheetTitle>
          <SheetDescription>{item?.name ?? ""}</SheetDescription>
        </SheetHeader>
        {item ? (
          <dl className="flex flex-col gap-3 px-4 text-sm">
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colId")}</dt>
              <dd className="tabular-nums">{formatCount(item.id)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colName")}</dt>
              <dd className="text-right">{item.name}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colPrice")}</dt>
              <dd className="tabular-nums">{formatMoney(item.price)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colQuantity")}</dt>
              <dd className="tabular-nums">{formatCount(item.quantity)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colCreatedAt")}</dt>
              <dd>{formatDateTime(item.createdAt)}</dd>
            </div>
            <div className="flex justify-between gap-4">
              <dt className="text-muted-foreground">{t("demo:colUpdatedAt")}</dt>
              <dd>{formatDateTime(item.updatedAt)}</dd>
            </div>
          </dl>
        ) : null}
        <SheetFooter>
          <Button onClick={() => item && onEdit(item.id)}>{t("demo:edit")}</Button>
          <Button variant="destructive" onClick={() => item && onDelete(item.id)}>
            {t("demo:delete")}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}
