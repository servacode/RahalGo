"use client";

/**
 * ══════════════════════════════════════════════════════════════════════
 * **سؤالُ «تريد استقبال الأمانة؟» ولافتةُ المشاركة — للطرف الآخر في الطلب**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-١١-٢٨؛ الحالةُ في `lib/customer/party.tsx`.) **البطاقةُ لا تُظهر إلّا**: العنوانَ
 * (رقمَ المرسل أو اسمَ المتجر) وحالةَ الطلب وسطرَ الكابتن **وكودَ الاستلام إن وُجد** — ولا مال، إلّا خيارَ
 * «ادفع الأجرة من محفظتي» حين يكون هو دافعَها ورصيدُه يكفي (قرارُ المالك ٢٠٢٦-١١-٢٨).
 * **والكابتنُ بالتسمية الثابتةِ لا باسمه**: المحرّكُ لا يبعث اسماً.
 */

import { useState } from "react";
import { createPortal } from "react-dom";
import { getMessages, defaultLocale, withPlatform, fmtMoney } from "@rahalgo/i18n";
import { Alert, Button, IconLocation, usePlatform } from "@rahalgo/ui";
import { canPayFee, canPayFeeLate, usePartyOrders, type PartyView } from "@/lib/customer/party";
import { statusLabel } from "@/lib/customer/texts";

const m = getMessages(defaultLocale);
const P = m.shop.party;

function useTitle() {
  const { name } = usePlatform();
  return (o: PartyView): string => {
    if (o.kind === "amanah") {
      return o.sender_phone
        ? P.askAmanah.replace("{phone}", o.sender_phone)
        : withPlatform(P.askAmanahNoPhone, name);
    }
    if (o.kind === "delivery") return P.askDelivery.replace("{store}", o.store_name ?? "");
    return withPlatform(P.askOrder, name);
  };
}

/** **الحالةُ والكابتنُ والكود** — كلُّ ما تُظهره البطاقة بعد العنوان. */
function Details({ o }: { o: PartyView }) {
  const { name } = usePlatform();
  return (
    <ul className="mt-2 space-y-1 text-xs text-ink-muted">
      <li>{P.status.replace("{status}", statusLabel(o.status))}</li>
      {o.captain_assigned && <li>{withPlatform(P.captain, name)}</li>}
      {o.code ? <li className="font-bold text-ink">{P.code.replace("{code}", o.code)}</li> : null}
      {o.fee_paid ? <li className="font-bold text-success">{P.feePaid.replace("{fee}", fmtMoney(o.fee ?? 0))}</li> : null}
    </ul>
  );
}

/** **نافذةُ السؤال** — تُركَّب في القشرة، وتُفتح من اللافتة أو من `?party=`. */
export function PartyAsk() {
  const party = usePartyOrders();
  const title = useTitle();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [payFee, setPayFee] = useState(false);
  const o = party.shownId ? (party.orders ?? []).find((x) => x.order_id === party.shownId) : undefined;
  if (!o || o.answer !== "" || typeof document === "undefined") return null;

  const send = async (a: "yes" | "no") => {
    setBusy(true);
    setErr("");
    const e = await party.answer(o.order_id, a, a === "yes" && canPayFee(o) && payFee);
    setErr(e);
    setBusy(false);
  };

  return createPortal(
    <div className="fixed inset-0 z-[80] flex items-end justify-center scrim p-0 sm:items-center sm:p-4">
      <div role="alertdialog" aria-modal="true" aria-labelledby="party-t" className="w-full surface-modal p-5 sm:max-w-md">
        <h2 id="party-t" className="heading-card">
          {title(o)}
        </h2>
        <Details o={o} />
        {canPayFee(o) && (
          <label className="mt-3 flex cursor-pointer items-start gap-2 text-sm">
            <input
              type="checkbox"
              className="mt-1 size-4 shrink-0"
              checked={payFee}
              disabled={busy}
              onChange={(e) => setPayFee(e.target.checked)}
            />
            <span>
              <span className="font-bold">{P.payFee.replace("{balance}", fmtMoney(o.wallet_balance ?? 0))}</span>
              <span className="block text-xs text-ink-muted">{P.payFeeNote.replace("{fee}", fmtMoney(o.fee ?? 0))}</span>
            </span>
          </label>
        )}
        {err && <Alert>{err}</Alert>}
        <div className="mt-4 flex flex-col gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={() => void send("yes")}
            className="w-full rounded-control bg-success px-4 py-3 text-sm font-bold text-on-bright transition-opacity hover:opacity-90 disabled:opacity-60"
          >
            {P.yes}
          </button>
          <Button variant="danger" className="w-full py-3" disabled={busy} onClick={() => void send("no")}>
            {P.no}
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/** **لافتةُ «بانتظار ردّك»** للرئيسيّة — النقرُ يفتح البطاقة. */
export function PartyWaiting() {
  const party = usePartyOrders();
  const waiting = (party.orders ?? []).filter((o) => o.open && o.answer === "");
  if (waiting.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      {waiting.map((o) => (
        <button
          key={o.order_id}
          type="button"
          onClick={() => party.show(o.order_id)}
          className="surface-inset flex w-full items-center gap-3 p-3 text-start"
        >
          <IconLocation size={20} className="shrink-0 text-success" />
          <span className="text-sm font-bold">{o.kind === "amanah" ? P.waitingAmanah : P.waitingOrder}</span>
        </button>
      ))}
    </div>
  );
}

/**
 * **زرُّ «ادفع الأجرة من محفظتي» بعد «نعم»** (قرارُ المالك ٢٠٢٦-١١-٢٩) — لمن لم يختره مع «نعم» والأجرةُ ما زالت عليه
 * ورصيدُه يكفيها كلَّها. البابُ نفسُه (`pay-fee`): مرّةً واحدة.
 */
function PayFeeLate({ o }: { o: PartyView }) {
  const party = usePartyOrders();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  if (!canPayFeeLate(o)) return null;
  const pay = async () => {
    setBusy(true);
    setErr("");
    setErr(await party.payFee(o.order_id));
    setBusy(false);
  };
  return (
    <div className="space-y-1 pt-1">
      <p className="text-xs text-ink-muted">{P.payFeeNote.replace("{fee}", fmtMoney(o.fee ?? 0))}</p>
      <button
        type="button"
        disabled={busy}
        onClick={() => void pay()}
        className="w-full rounded-control bg-success px-4 py-2 text-sm font-bold text-on-bright transition-opacity hover:opacity-90 disabled:opacity-60"
      >
        {P.payFee.replace("{balance}", fmtMoney(o.wallet_balance ?? 0))}
      </button>
      {err && <Alert>{err}</Alert>}
    </div>
  );
}

/** **لافتةُ «عم نشارك موقعك»** مع «إيقاف» — لكلّ طلبٍ يشارك؛ ومعها «ادفع الأجرة من محفظتي» إن بقيت عليه. */
export function PartySharing() {
  const party = usePartyOrders();
  const { name } = usePlatform();
  const rows = (party.orders ?? []).filter((o) => party.sharingIds.includes(o.order_id));
  // **وقال «نعم» ثمّ أوقف المشاركة** — والأجرةُ ما زالت عليه: الزرُّ في بطاقةٍ وحدَه.
  const payOnly = (party.orders ?? []).filter((o) => !party.sharingIds.includes(o.order_id) && canPayFeeLate(o));
  if (rows.length === 0 && payOnly.length === 0) return null;
  return (
    <>
      {payOnly.map((o) => (
        <div key={o.order_id} className="surface-inset space-y-1 p-3">
          <Details o={o} />
          <PayFeeLate o={o} />
        </div>
      ))}
      {rows.map((o) => (
        <div key={o.order_id} className="surface-inset space-y-1 p-3">
          <div className="flex flex-wrap items-center gap-3">
            <IconLocation size={20} className="shrink-0 text-success motion-safe:animate-pulse" />
            <p className="min-w-0 flex-1 text-sm font-bold">
              {withPlatform(o.kind === "amanah" ? P.sharingAmanah : P.sharingOrder, name)}
            </p>
            <Button variant="secondary" onClick={() => void party.stop(o.order_id)}>
              {P.stop}
            </Button>
          </div>
          <Details o={o} />
          <PayFeeLate o={o} />
        </div>
      ))}
    </>
  );
}
