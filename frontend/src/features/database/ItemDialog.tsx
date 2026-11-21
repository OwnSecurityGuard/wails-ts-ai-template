import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import type { DemoItem } from "@/lib/api";

export type ItemValues = { name: string; price: number; quantity: number };

export function ItemDialog({
  open,
  item,
  busy,
  serverError,
  onClose,
  onSubmit,
}: {
  open: boolean;
  item: DemoItem | null;
  busy: boolean;
  serverError: string | null;
  onClose: () => void;
  onSubmit: (values: ItemValues) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [price, setPrice] = useState("");
  const [quantity, setQuantity] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  // 每次打开重新播种：编辑必须从库里那一行起步（item 由父组件 Get 来），
  // 新建则是三个空值。localError 也跟着清掉，否则上一次失败的提示会挂在下次打开的弹窗上。
  useEffect(() => {
    if (!open) return;
    setName(item?.name ?? "");
    setPrice(item ? String(item.price) : "");
    setQuantity(item ? String(item.quantity) : "");
    setLocalError(null);
  }, [open, item]);

  async function submit() {
    const parsedPrice = Number(price);
    const parsedQuantity = Number(quantity);
    // 这里只挡 JS 自己的陷阱：input[type=number] 的 value 永远是字符串，
    // 而 trim 之后 Number("") 还等于 0——不挡就会把"空"存成 0 并返回成功。
    // "名称必填"不在这里挡：后端 repo 已经挡了（Task 26 定的分工——非空归后端，数字区间归前端）。
    if (
      price.trim() === "" ||
      quantity.trim() === "" ||
      !Number.isFinite(parsedPrice) ||
      !Number.isInteger(parsedQuantity)
    ) {
      setLocalError(t("demo:numberInvalid"));
      return;
    }
    setLocalError(null);
    await onSubmit({ name: name.trim(), price: parsedPrice, quantity: parsedQuantity });
  }

  const error = localError ?? serverError;

  return (
    <Dialog
      open={open}
      onOpenChange={(next: boolean) => {
        if (!next) onClose();
      }}
    >
      <DialogContent closeLabel={t("common:close")}>
        <DialogHeader>
          <DialogTitle>{t(item ? "demo:editTitle" : "demo:createTitle")}</DialogTitle>
          <DialogDescription>{t("demo:formHint")}</DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-4">
          <Field>
            <FieldLabel htmlFor="item-name">{t("demo:colName")}</FieldLabel>
            <Input
              id="item-name"
              aria-invalid={Boolean(error)}
              aria-describedby={error ? "item-error" : undefined}
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field>
              <FieldLabel htmlFor="item-price">{t("demo:colPrice")}</FieldLabel>
              <Input
                id="item-price"
                type="number"
                step="0.01"
                aria-invalid={Boolean(error)}
                aria-describedby={error ? "item-error" : undefined}
                value={price}
                onChange={(event) => setPrice(event.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="item-quantity">{t("demo:colQuantity")}</FieldLabel>
              <Input
                id="item-quantity"
                type="number"
                step="1"
                aria-invalid={Boolean(error)}
                aria-describedby={error ? "item-error" : undefined}
                value={quantity}
                onChange={(event) => setQuantity(event.target.value)}
              />
            </Field>
          </div>
          {error ? (
            <p id="item-error" role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("demo:cancel")}
          </Button>
          <Button disabled={busy} onClick={() => void submit()}>
            {t(busy ? "demo:saving" : "demo:save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
