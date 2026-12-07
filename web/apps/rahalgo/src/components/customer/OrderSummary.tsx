"use client";

/**
 * **بطاقةُ الطلب في القائمة** — رقمُه وحالُه ومراحلُه وما فيه وإجماليُّه.
 *
 * **ولا اسمَ متجرٍ في طلب الزبون** — يُنقّى في المحرّك (`redactAllForCustomer`)،
 * **وما في الطلب نصٌّ مختصرٌ يرسله المحرّك** (`items_preview`).
 */

import Link from "next/link";
import { useState } from "react";
import { getMessages, defaultLocale, fmtDateTime, fmtRef, fmtNum } from "@rahalgo/i18n";
import { Money, StatusChip, IconNext, IconChevronDown } from "@rahalgo/ui";
import { statusLabel } from "@/lib/customer/texts";
import { ENDED, type MyOrder } from "@/lib/customer/types";
import { itemsTitleParts, itemsTitleText } from "@/lib/customer/orderTitle";
import { OUTLINE_CARD, orderStatusTone } from "./kit";
import { ReorderButton } from "./ReorderButton";
import { OrderEta, OrderInvoice, OrderStages } from "./orderParts";
import { CustomPhotoGrid } from "@/components/CustomPhotos";

const m = getMessages(defaultLocale);
const O = m.shop.orders;

/**
 * **لونُ الشارة يقول الحالَ قبل أن تُقرأ** — رقاقةُ الحال المشتركة (`StatusChip`) بنبرة `orderStatusTone`
 * (مرآةُ `statusTone` في `Status.kt`): الانتظارُ تحذير، والعملُ عليه معلومة، والتسليمُ نجاح، وما سقط خطر.
 */
export function OrderStatusChip({ status }: { status: string }) {
  return <StatusChip tone={orderStatusTone(status)}>{statusLabel(status)}</StatusChip>;
}

/**
 * **عنوانُ البطاقة** (تدقيق D3) — مرآةُ `orderTitle` في `OrderCard.kt`: اسمُ المتجر، وللخاصّ لفظُه،
 * وإلّا أوّلُ صنفٍ وبعده «+N» أصنافٍ أخرى (لا قطع) أو «× كميّته» (`orderTitle.ts`). **واسمُ المتجر يصل الزبونَ
 * من المحرّك منذ ٢٠٢٦-١١-١١** (قرارُ المالك)، وطلبُ عدّة محطّاتٍ بلا اسمٍ فيُعرض أوّلُ صنفٍ.
 */
export function orderTitle(order: MyOrder): string {
  if (order.kind === "custom") return order.custom_mode === "amanah" ? O.titleAmanah : O.titleCustom;
  if (order.merchant_name) return order.merchant_name;
  return itemsTitleText(itemsTitleParts(order.items, order.items_preview, m.common.listSep.trim()), fmtNum) || O.titleFallback;
}

export function OrderSummary({ order, onHide }: { order: MyOrder; onHide?: (id: string) => void }) {
  const live = !ENDED.has(order.status);
  /* **المنتهي بطاقةٌ مطويّةٌ تُفتح بلمسة** (قرارُ المالك ٢٠٢٦-١١-١١، تدقيق D3) — متجرٌ وحالٌ وإجماليٌّ وتاريخ،
     **بلا شريطِ مراحل** (لا مراحلَ لطلبٍ انتهى)؛ والجاري مفتوحٌ كما كان. */
  const [expanded, setExpanded] = useState(live);
  const collapsed = !live && !expanded;
  const href = `/orders/${order.id}`;
  /* **فاتورةٌ جدولٌ كاملٌ في البطاقة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — بدل «شاورما دجاج، شاورما دجاج»،
     بنودُها ومجاميعُها في الأعمدة نفسِها (`OrderInvoice`). */
  const invoice = order.kind !== "custom" && (order.items ?? []).length > 0;
  if (collapsed) {
    return (
      <div className={`${OUTLINE_CARD} flex flex-col gap-rg-sm`}>
      <button
        type="button"
        onClick={() => setExpanded(true)}
        aria-expanded={false}
        aria-label={`${orderTitle(order)} — ${O.expand}`}
        className="flex w-full flex-col gap-rg-sm text-start"
      >
        <span className="flex items-center justify-between gap-rg-sm">
          <span className="flex min-w-0 items-baseline gap-rg-sm">
            <span className="truncate text-card-title">{orderTitle(order)}</span>
            <span className="shrink-0 text-caption tabular-nums text-ink-muted" dir="ltr">
              #{fmtRef(order.number)}
            </span>
          </span>
          <IconChevronDown size={16} className="shrink-0 text-ink-muted" />
        </span>
        <span className="flex items-center justify-between gap-rg-sm">
          <OrderStatusChip status={order.status} />
          <Money value={order.total} className="text-price text-accent-text" />
        </span>
        <span className="text-caption text-ink-muted">{fmtDateTime(order.created_at)}</span>
      </button>
      <ReorderButton order={order} />
      {!live && onHide && (
        <button type="button" onClick={() => onHide(order.id)} className="self-start text-xs text-danger underline">
          {O.hideOne}
        </button>
      )}
      </div>
    );
  }
  return (
    <div className={`${OUTLINE_CARD} flex flex-col gap-3`}>
      <Link href={href} className="flex flex-col gap-3 transition-transform active:scale-[0.99]">
        <div className="flex items-baseline justify-between gap-rg-sm">
          <span className="min-w-0 truncate text-card-title">{orderTitle(order)}</span>
          <span className="shrink-0 text-caption tabular-nums text-ink-muted" dir="ltr">
            #{fmtRef(order.number)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-rg-sm">
          <OrderStatusChip status={order.status} />
        </div>
        {order.kind === "custom" && order.custom_request && (
          <p className="line-clamp-2 text-sm">
            {O.wanted} {order.custom_request}
          </p>
        )}
        {order.kind === "custom" && <CustomPhotoGrid urls={order.custom_photos} label={false} />}
        {live && <OrderStages order={order} />}
        {live && <OrderEta order={order} />}
        {!invoice && order.items_preview && <p className="line-clamp-2 text-xs text-ink-muted">{order.items_preview}</p>}
      </Link>
      {invoice && <OrderInvoice order={order} totals />}
      <Link href={href} className="flex items-center justify-between gap-2 text-sm">
        <span className="text-xs text-ink-muted">{fmtDateTime(order.created_at)}</span>
        <span className="flex items-center gap-1 font-bold text-accent-text">
          {!invoice && <Money value={order.total} />}
          <IconNext size={16} className="text-ink-muted" />
        </span>
      </Link>
      <ReorderButton order={order} />
      {!live && onHide && (
        <button type="button" onClick={() => onHide(order.id)} className="self-start text-xs text-danger underline">
          {O.hideOne}
        </button>
      )}
      {!live && (
        <button type="button" onClick={() => setExpanded(false)} className="self-start text-xs text-ink-muted underline">
          {O.collapse}
        </button>
      )}
    </div>
  );
}
