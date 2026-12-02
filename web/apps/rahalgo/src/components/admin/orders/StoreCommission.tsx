"use client";

/**
 * **سؤالُ العمولة عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — جوابُ الكابتن على الكرت، وتصحيحُه بسببٍ مكتوب،
 * و«عمولات ما دفعها المتجر» بصفحته. **والحكمُ كلُّه في المحرّك** (`/admin/orders/{id}/store-commission`).
 */
import { useEffect, useState } from "react";
import { getMessages, defaultLocale, errorText, fmtDate, fmtMoney } from "@rahalgo/i18n";
import { Alert, Badge, FormActions, Input, Modal, Money, Select } from "@rahalgo/ui";
import { api } from "@/lib/api";
import { useCanCall, useCanOpen } from "@/lib/policy";
import { OpenLink } from "@/components/admin/OpenLink";

export const SC = getMessages(defaultLocale).admin.storeCommissionAsk;

export interface StoreCommissionAnswer {
  answer: string;
  merchant_id: string;
  currency: string;
  cut: number;
  debt_cut: number;
  received: number;
  booked_full?: number | null;
  booked_realized?: number | null;
  corrections: number;
  correction_reason: string;
}

const ANSWERS = SC.answers as Record<string, string>;
const VARIANT: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  full: "success",
  partial: "warning",
  refused: "danger",
  forgot: "warning",
  other_yes: "success",
  other_no: "neutral",
};

/** **المبلغُ بعملته** — الدولارُ سنتات. */
function amountText(v: number, currency: string): string {
  return currency === "USD" ? `$${(v / 100).toFixed(2)}` : fmtMoney(v);
}

export function StoreCommissionBadge({ sc }: { sc: StoreCommissionAnswer }) {
  const label = ANSWERS[sc.answer] ?? sc.answer;
  const amount = sc.answer === "partial" || sc.answer === "other_yes" ? ` ${amountText(sc.received, sc.currency)}` : "";
  return (
    <span className="flex flex-wrap items-center gap-1">
      <Badge variant={VARIANT[sc.answer] ?? "neutral"}>
        {label}
        {amount}
      </Badge>
      {sc.corrections > 0 && (
        <span className="text-xs text-ink-muted" title={sc.correction_reason}>
          {SC.corrected}
        </span>
      )}
    </span>
  );
}

const FIX_ROUTE = ["POST", "/orders/{id}/store-commission"] as const;
const FIXABLE = new Set(["picked_up", "on_the_way", "at_dropoff", "delivered"]);

/** **مَن يملك التصحيح ومتى** — بابُ المحرّك نفسُه. */
export function useCanFixCommission(status: string, sc?: StoreCommissionAnswer | null): boolean {
  const can = useCanCall()(...FIX_ROUTE);
  return can && !!sc && FIXABLE.has(status);
}

export function FixCommissionDialog({
  orderId,
  orderNumber,
  sc,
  onClose,
  onDone,
}: {
  orderId: string;
  orderNumber: number;
  sc: StoreCommissionAnswer;
  onClose: () => void;
  onDone: () => void;
}) {
  const options = sc.merchant_id ? ["full", "partial", "refused", "forgot"] : ["other_yes", "other_no"];
  const [answer, setAnswer] = useState(options.includes(sc.answer) ? sc.answer : options[0]!);
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const needAmount = answer === "partial" || answer === "other_yes";
  return (
    <Modal open onClose={onClose} title={SC.fixTitle.replace("{o}", String(orderNumber))}>
      <form
        className="space-y-3"
        onSubmit={(ev) => {
          ev.preventDefault();
          if (!reason.trim()) {
            setError(SC.needReason);
            return;
          }
          setBusy(true);
          setError("");
          const units = sc.currency === "USD" ? Math.round(Number(amount) * 100) : Math.round(Number(amount));
          void (async () => {
            try {
              await api(`/api/v1/admin/orders/${orderId}/store-commission`, {
                method: "POST",
                body: JSON.stringify({ answer, amount: needAmount ? units : 0, reason: reason.trim() }),
              });
              onDone();
            } catch (err) {
              setError(errorText(err));
              setBusy(false);
            }
          })();
        }}
      >
        <p className="text-sm text-ink-muted">{SC.fixHint}</p>
        <Select id="fix-answer" label={SC.title} value={answer} onChange={(ev) => setAnswer(ev.target.value)}>
          {options.map((a) => (
            <option key={a} value={a}>
              {ANSWERS[a]}
            </option>
          ))}
        </Select>
        {needAmount && (
          <Input
            id="fix-amount"
            label={sc.currency === "USD" ? SC.amountUsd : SC.amount}
            inputMode="decimal"
            required
            value={amount}
            onChange={(ev) => setAmount(ev.target.value)}
          />
        )}
        <Input
          id="fix-reason"
          label={SC.reason}
          required
          maxLength={300}
          value={reason}
          onChange={(ev) => setReason(ev.target.value)}
        />
        {error && <Alert>{error}</Alert>}
        <FormActions submit onCancel={onClose} busy={busy} saveLabel={SC.save} />
      </form>
    </Modal>
  );
}

interface UnpaidRow {
  order_id: string;
  number: number;
  at: string;
  answer: string;
  amount: number;
  debt: number;
  open: number;
  driver: string;
}

/** **«عمولات ما دفعها المتجر»** — بصفحة المتجر، لمن يقرأ المال. */
export function UnpaidCommissions({ merchantId }: { merchantId: string }) {
  const canRead = useCanCall()("GET", "/merchants/{id}/unpaid-commissions");
  const canOrder = useCanOpen().order;
  const [rows, setRows] = useState<UnpaidRow[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!canRead) return;
    let live = true;
    api<{ rows: UnpaidRow[] }>(`/api/v1/admin/merchants/${merchantId}/unpaid-commissions`)
      .then((r) => live && setRows(r?.rows ?? []))
      .catch((err) => live && setError(errorText(err)));
    return () => {
      live = false;
    };
  }, [canRead, merchantId]);
  if (!canRead || (!error && (rows?.length ?? 0) === 0)) return null;
  const open = (rows ?? []).reduce((n, r) => n + r.open, 0);
  return (
    <section className="space-y-2">
      <h3 className="flex flex-wrap items-center justify-between gap-2 text-sm font-bold">
        <span>{SC.unpaidTitle}</span>
        {open > 0 && (
          <span className="flex items-center gap-1 text-danger">
            {SC.unpaidOpen} <Money value={open} small />
          </span>
        )}
      </h3>
      {error && <Alert>{error}</Alert>}
      <ul className="space-y-1.5">
        {(rows ?? []).map((r) => (
          <li key={r.order_id} className="surface-inset flex flex-wrap items-center justify-between gap-2 p-2 text-sm">
            <OpenLink href={`/dashboard/orders?q=${r.number}`} allowed={canOrder}>
              #{r.number}
            </OpenLink>
            <span className="text-xs text-ink-muted">{fmtDate(r.at)}</span>
            <span className="text-xs">{r.driver}</span>
            <Badge variant={VARIANT[r.answer] ?? "neutral"}>{ANSWERS[r.answer] ?? r.answer}</Badge>
            <Money value={r.amount} small />
            <span className="text-xs text-ink-muted">
              {r.answer === "forgot" ? SC.byCaptain : r.open > 0 ? SC.stillOpen.replace("{n}", fmtMoney(r.open)) : SC.paid}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
