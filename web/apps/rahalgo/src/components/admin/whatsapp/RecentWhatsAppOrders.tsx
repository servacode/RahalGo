"use client";

/**
 * ══════════════════════════════════════════════════════════════════════
 * **«آخر طلبات الواتساب»** — قرارُ المالك ٢٠٢٦-١١-٠٥
 * ══════════════════════════════════════════════════════════════════════
 *
 * آخرُ عشرين طلباً بحالها وسائقها وأجرتها (`GET /admin/whatsapp-orders`)، **و«إلغاء الطلب»
 * قبل الاستلام بسببٍ إلزاميّ** (`POST /admin/whatsapp-orders/{id}/cancel`) — والمحرّكُ يحكم:
 * بعد الاستلام يُقال «الحلّ من بطاقة الطلب».
 *
 * **و«بدّل السائق» قبل الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٨) — يُعاد للطابور بسبب، ثمّ يُختار سائقٌ آخر.
 *
 * **ومن هنا إلى لوحة الطلبات وسجلّها** بفلتر «طلبات الواتساب» — الطلبُ طلبٌ نظاميٌّ هناك.
 *
 * **و«تعديل العنوان» قبل التسليم** (ملحقُ المالك ٢٠٢٦-١١-٠٥، د: «نحن رح نعبيه يدوي») — المستلِمُ
 * كتب عنوانَه بالتفصيل على الواتساب فيعبّيه الموظّف (`POST /admin/whatsapp-orders/{id}/address`)،
 * ويصل السائقَ في لحظته. **و«بلا موقع» على الطلب الذي لم يصل موقعُ مستلِمه بعد.**
 *
 * **والجاريةُ أوّلاً وخمسون** (الخادم) — طلبٌ مفتوحٌ يوم العجقة لا يغيب خلف المنتهية. **والقائمةُ
 * حيّة**: كلُّ حركةٍ في طلب واتساب (وصولُ الموقع، سائقٌ أخذه، تسليم) تُعيد قراءتها.
 */

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { getMessages, defaultLocale, errorText, fmtDamascusTime, fmtMoney, fmtUsd } from "@rahalgo/i18n";
import {
  AdminCard,
  AdminEmpty,
  AdminLoading,
  AdminReload,
  Alert,
  Badge,
  Button,
  FormActions,
  IconWhatsApp,
  Input,
  Modal,
  Row,
  RowList,
  StatusBadge,
  Textarea,
  useLiveEvent,
} from "@rahalgo/ui";
import { api } from "@/lib/api";
import { fill } from "@/lib/customer/texts";
import { AssignDialog } from "../orders/AssignDialog";
import { FeeEditor, FEE_EDIT_ROUTE } from "../orders/FeeEditor";
import { GoodsEditor, GOODS_EDIT_ROUTE } from "../orders/GoodsEditor";
import { useCanCall } from "@/lib/policy";
import { AmanahPointsSection } from "../orders/CardSections";

const m = getMessages(defaultLocale);
const W = m.admin.whatsappOrders;

/** **طلبٌ في القائمة** — من حمولة المكتب. */
interface WaRow {
  id: string;
  number: number;
  status: string;
  created_at: string;
  merchant_name: string;
  customer_name: string;
  driver_name?: string | null;
  delivery_fee: number;
  address_text?: string;
  dropoff_known?: boolean;
  /** **ثمنُ الطلب كتبه السائق** (قرارُ المالك ٢٠٢٦-١١-٠٦) — ووصل الزبونَ برسالة. */
  fetch_amount?: number | null;
  /** **عملةُ ثمن الطلب** — والدولارُ بالسنتات. */
  amount_currency?: string;
  /** **ما أُعفي من الأجرة** — فالأجرةُ قبل الإعفاء `delivery_fee + free_waived`. */
  free_waived?: number;
  /** **«أمانة من شخص»، وانتظارُها موقعَ صاحبها** (قرارُ المالك ٢٠٢٦-١١-١١) — غلافُ القائمة. */
  wa_amanah?: boolean;
  pickup_pending?: boolean;
  /** **ناطر موقع الزبون** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — «مقبول» ما نزل للكباتن، والأجرةُ من موقعه. */
  location_hold?: boolean;
  /** **نقطتا الأمانة وطرفاها** (قرارُ المالك ٢٠٢٦-١١-١٢) — صندوقا «الاستلام من» و«التسليم لـ». */
  merchant_phone?: string;
  customer_phone?: string;
  customer_phone_masked?: string;
  pickup_lat?: number | null;
  pickup_lng?: number | null;
  pickup_address?: string;
  /** **للتعديل** (٢٠٢٦-١١-٢٤) — التفاصيلُ وملاحظةُ الكابتن، ومتجرُنا اسمُه من ملفّه فلا يُعدَّل. */
  parcel_note?: string;
  notes?: string;
  pickup_merchant_id?: string;
  lat?: number | null;
  lng?: number | null;
}

/** **قبل الاستلام وحدَه** — والمحرّكُ يحرسه (`wa_cancel_after_pickup`). و«مقبول» أمانةٌ تنتظر موقعَ صاحبها. */
const CANCELLABLE = new Set(["accepted", "dispatching", "assigned", "at_pickup"]);
/** **«بدّل السائق» قبل الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٨) — والمحرّكُ يحرسه، ولا يعود لمن تُرك. */
const DRIVER_CHANGEABLE = new Set(["assigned", "at_pickup"]);
/** **قبل التسليم** — والمحرّكُ يحرسه (`wa_address_closed`). */
const ADDRESS_EDITABLE = new Set(["accepted", "dispatching", "assigned", "at_pickup", "picked_up", "on_the_way", "at_dropoff"]);

export function RecentWhatsAppOrders({ refresh }: { refresh: number }) {
  const [rows, setRows] = useState<WaRow[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [target, setTarget] = useState<WaRow | null>(null);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [done, setDone] = useState("");
  const [addrTarget, setAddrTarget] = useState<WaRow | null>(null);
  const [addrText, setAddrText] = useState("");
  const [swapTarget, setSwapTarget] = useState<WaRow | null>(null);
  const [dispatchFor, setDispatchFor] = useState<WaRow | null>(null);
  const [assignFor, setAssignFor] = useState<WaRow | null>(null);
  // **«بدّل السائق» = اختيارُ السائق الجديد بنفس النافذة** (طلبُ المالك ٢٠٢٦-١١-٠٩) — لا رجوعَ للتوزيع.
  const [swapFor, setSwapFor] = useState<WaRow | null>(null);
  /** **«تعديل الأجرة» و«عدّل ثمن الطلب» من القائمة** (قرارُ المالك ٢٠٢٦-١١-١٨) — بنفس نافذتَي كرت اللوحة. */
  const [feeFor, setFeeFor] = useState<WaRow | null>(null);
  const [goodsFor, setGoodsFor] = useState<WaRow | null>(null);
  const canCall = useCanCall();
  const canFee = canCall(...FEE_EDIT_ROUTE);
  const canGoods = canCall(...GOODS_EDIT_ROUTE);
  const canEdit = canCall("PATCH", "/whatsapp-orders/{id}");
  /** **«تعديل الطلب» من الكرت مباشرةً** (طلبُ المالك ٢٠٢٦-١١-٢٤) — المكتوبُ كلُّه بنافذةٍ وحدة. */
  const [editFor, setEditFor] = useState<WaRow | null>(null);
  const [form, setForm] = useState<Record<string, string>>({});
  const setF = (k: string) => (v: string) => setForm((f) => ({ ...f, [k]: v }));

  function openEdit(o: WaRow) {
    setEditFor(o);
    setForm({
      details: o.parcel_note ?? "",
      recipient_name: o.customer_name ?? "",
      address_text: o.address_text ?? "",
      driver_note: o.notes ?? "",
      store_name: o.merchant_name ?? "",
      store_phone: o.merchant_phone ?? "",
      store_address: o.pickup_address ?? "",
    });
    setErr("");
    setDone("");
  }

  async function saveEdit() {
    if (!editFor || busy) return;
    const body: Record<string, string> = {
      details: form.details ?? "",
      recipient_name: form.recipient_name ?? "",
      address_text: form.address_text ?? "",
      driver_note: form.driver_note ?? "",
    };
    if (!editFor.pickup_merchant_id) {
      body.store_name = form.store_name ?? "";
      body.store_phone = form.store_phone ?? "";
      body.store_address = form.store_address ?? "";
    }
    setBusy(true);
    setErr("");
    try {
      await api(`/api/v1/admin/whatsapp-orders/${editFor.id}`, { method: "PATCH", body: JSON.stringify(body) });
      setDone(fill(W.editSaved, { n: editFor.number }));
      setEditFor(null);
      void load();
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const load = useCallback(async () => {
    try {
      const r = await api<{ orders: WaRow[] }>("/api/v1/admin/whatsapp-orders");
      setRows(r.orders ?? []);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, refresh]);

  // **حيّةٌ بلا تحديث** — حركةُ طلب واتساب أو إشارةُ المكتب (`touch("orders")`) تُعيد القراءة،
  // **مجمّعةً بنصف ثانية** فلا تُقرأ عشرَ مرّاتٍ لعشر حركات.
  const pending = useRef<ReturnType<typeof setTimeout> | null>(null);
  useLiveEvent((event) => {
    const origin = (event.order as { origin?: string } | undefined)?.origin;
    if ((event.type === "order" && origin === "whatsapp") || event.type === "orders") {
      if (pending.current) clearTimeout(pending.current);
      pending.current = setTimeout(() => void load(), 500);
    }
  });
  useEffect(
    () => () => {
      if (pending.current) clearTimeout(pending.current);
    },
    [],
  );

  async function cancel() {
    if (!target || busy) return;
    if (!reason.trim()) {
      setErr(W.cancelReason);
      return;
    }
    setBusy(true);
    setErr("");
    try {
      await api(`/api/v1/admin/whatsapp-orders/${target.id}/cancel`, {
        method: "POST",
        body: JSON.stringify({ reason: reason.trim() }),
      });
      setDone(fill(W.cancelled, { n: target.number }));
      setTarget(null);
      setReason("");
      void load();
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  /** **«نزّل للكباتن»** — طلبٌ ينتظر موقعَ الزبون ينزّله الموظّفُ بيده بسببٍ يُسجَّل (قرارُ المالك ٢٠٢٦-١٢-٠٩). */
  async function dispatchNow() {
    if (!dispatchFor || busy) return;
    if (!reason.trim()) {
      setErr(W.dispatchNowReason);
      return;
    }
    setBusy(true);
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${dispatchFor.id}/transition`, {
        method: "POST",
        body: JSON.stringify({ to: "dispatching", note: reason.trim() }),
      });
      setDone(fill(W.dispatched, { n: dispatchFor.number }));
      setDispatchFor(null);
      setReason("");
      void load();
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  /** **«بدّل السائق»** — يُعاد للطابور بسببٍ يُسجَّل، ثمّ يُختار سائقٌ أو يُترك للتوزيع. */
  async function releaseDriver() {
    if (!swapTarget || busy) return;
    if (!reason.trim()) {
      setErr(W.changeDriverReason);
      return;
    }
    setBusy(true);
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${swapTarget.id}/transition`, {
        method: "POST",
        body: JSON.stringify({ to: "dispatching", note: reason.trim() }),
      });
      setDone(fill(W.driverReleased, { n: swapTarget.number }));
      setAssignFor(swapTarget);
      setSwapTarget(null);
      setReason("");
      void load();
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  /** **«تعديل العنوان»** — يُحفظ ويصل السائقَ، والسجلُّ يحمل القديمَ والجديد. */
  async function saveAddress() {
    if (!addrTarget || busy) return;
    if (!addrText.trim()) {
      setErr(fill(W.missing, { fields: W.address }));
      return;
    }
    setBusy(true);
    setErr("");
    try {
      await api(`/api/v1/admin/whatsapp-orders/${addrTarget.id}/address`, {
        method: "POST",
        body: JSON.stringify({ address_text: addrText.trim() }),
      });
      setDone(fill(W.addressSaved, { n: addrTarget.number }));
      setAddrTarget(null);
      void load();
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <AdminCard
      title={W.recent}
      padded={false}
      actions={
        <span className="flex flex-wrap gap-3 text-sm">
          <Link className="underline" href="/dashboard/orders?kind=whatsapp">
            {W.allOpen}
          </Link>
          <Link className="underline" href="/dashboard/history?kind=whatsapp">
            {W.history}
          </Link>
        </span>
      }
    >
      {done && (
        <div className="px-4 pb-3 lg:px-5">
          <Alert tone="success">{done}</Alert>
        </div>
      )}
      {rows === null && !failed && <AdminLoading rows={3} />}
      {failed && <AdminReload onRetry={() => void load()} />}
      {rows && rows.length === 0 && <AdminEmpty icon={IconWhatsApp} title={W.recentEmpty} />}
      {rows && rows.length > 0 && (
        <RowList className="rounded-none border-0">
          {rows.map((o) => (
            <Row
              key={o.id}
              title={
                <span className="flex flex-wrap items-center gap-2">
                  <Link className="underline" href={`/dashboard/orders?id=${encodeURIComponent(o.id)}`}>
                    #{o.number}
                  </Link>
                  <StatusBadge domain="order" status={o.status} />
                  {o.wa_amanah && <Badge variant="info">{W.amanahBadge}</Badge>}
                  {o.location_hold && <Badge variant="warning">{W.locationHold}</Badge>}
                </span>
              }
              meta={
                o.wa_amanah ? (
                  <>
                    {/* **الأمانةُ بصندوقين جنب بعض** (قرارُ المالك ٢٠٢٦-١١-١٢) — كلٌّ بحال موقعه. */}
                    {fmtDamascusTime(o.created_at)} · {o.driver_name || W.noDriver}
                    <span className="mt-2 block text-ink">
                      <AmanahPointsSection
                        o={{ ...o, customer_phone: o.customer_phone ?? "", address_text: o.address_text ?? "" }}
                        live={ADDRESS_EDITABLE.has(o.status)}
                      />
                    </span>
                    {/* **ومبلغُ الأمانة إن وُجد** (قرارُ المالك ٢٠٢٦-١١-٢٧) — يدفعه الكابتن ويقبضه. */}
                    {o.fetch_amount != null && o.fetch_amount > 0 && (
                      <span className="block font-bold">{fill(W.amanahAmountLine, { goods: o.amount_currency === "USD" ? fmtUsd(o.fetch_amount) : fmtMoney(o.fetch_amount) })}</span>
                    )}
                  </>
                ) : (
                <>
                  {o.merchant_name} ← {o.customer_name} · {fmtDamascusTime(o.created_at)} ·{" "}
                  {o.driver_name || W.noDriver}
                  {o.address_text ? <span className="block">{o.address_text}</span> : null}
                  {o.pickup_pending && <span className="block text-warning">{W.pickupPending}</span>}
                  {o.dropoff_known === false && ADDRESS_EDITABLE.has(o.status) && (
                    <span className="block text-warning">{W.noPoint}</span>
                  )}
                  {o.fetch_amount != null && (
                    <span className="block font-bold">{fill(W.goodsLine, { goods: o.amount_currency === "USD" ? fmtUsd(o.fetch_amount) : fmtMoney(o.fetch_amount) })}</span>
                  )}
                </>
                )
              }
              trailing={
                <span className="flex flex-col items-end gap-1">
                  <span className="font-bold">{fmtMoney(o.delivery_fee + (o.free_waived ?? 0))}</span>
                  {canEdit && ADDRESS_EDITABLE.has(o.status) && (
                    <Button size="sm" onClick={() => openEdit(o)}>
                      {W.editOrder}
                    </Button>
                  )}
                  {ADDRESS_EDITABLE.has(o.status) && (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setAddrTarget(o);
                        setAddrText(o.address_text ?? "");
                        setErr("");
                        setDone("");
                      }}
                    >
                      {W.editAddress}
                    </Button>
                  )}
                  {canFee && ADDRESS_EDITABLE.has(o.status) && (
                    <Button size="sm" variant="secondary" onClick={() => setFeeFor(o)}>
                      {m.admin.ordersPage.feeEdit.button}
                    </Button>
                  )}
                  {canGoods && ADDRESS_EDITABLE.has(o.status) && (
                    <Button size="sm" variant="secondary" onClick={() => setGoodsFor(o)}>
                      {m.admin.ordersPage.goodsEdit.button}
                    </Button>
                  )}
                  {DRIVER_CHANGEABLE.has(o.status) && o.driver_name && (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setSwapFor(o);
                        setReason("");
                        setErr("");
                        setDone("");
                      }}
                    >
                      {W.changeDriver}
                    </Button>
                  )}
                  {o.location_hold && o.status === "accepted" && (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => {
                        setDispatchFor(o);
                        setReason("");
                        setErr("");
                        setDone("");
                      }}
                    >
                      {W.dispatchNow}
                    </Button>
                  )}
                  {CANCELLABLE.has(o.status) && (
                    <Button
                      size="sm"
                      variant="danger-outline"
                      onClick={() => {
                        setTarget(o);
                        setReason("");
                        setErr("");
                        setDone("");
                      }}
                    >
                      {W.cancel}
                    </Button>
                  )}
                </span>
              }
            />
          ))}
        </RowList>
      )}

      {feeFor && (
        <FeeEditor
          orderId={feeFor.id}
          orderNumber={feeFor.number}
          currentFee={feeFor.delivery_fee + (feeFor.free_waived ?? 0)}
          onClose={() => setFeeFor(null)}
          onDone={(res) => {
            setFeeFor(null);
            setDone(m.admin.ordersPage.feeEdit.done.replace("{total}", fmtMoney(res.new_total)));
            void load();
          }}
        />
      )}
      {goodsFor && (
        <GoodsEditor
          orderId={goodsFor.id}
          orderNumber={goodsFor.number}
          current={goodsFor.fetch_amount}
          currency={goodsFor.amount_currency}
          onClose={() => setGoodsFor(null)}
          onDone={() => {
            setGoodsFor(null);
            setDone(m.admin.ordersPage.goodsEdit.done);
            void load();
          }}
        />
      )}

      <Modal open={target !== null} onClose={() => setTarget(null)} title={target ? fill(W.cancelTitle, { n: target.number }) : W.cancel}>
        <div className="space-y-3">
          <Textarea label={W.cancelReason} value={reason} maxLength={300} autoGrow onChange={(e) => setReason(e.target.value)} />
          {err && <Alert tone="error">{err}</Alert>}
          <FormActions
            onSave={() => void cancel()}
            onCancel={() => setTarget(null)}
            busy={busy}
            tone="danger"
            saveLabel={W.cancelConfirm}
          />
        </div>
      </Modal>

      <Modal
        open={dispatchFor !== null}
        onClose={() => setDispatchFor(null)}
        title={dispatchFor ? fill(W.dispatchNowTitle, { n: dispatchFor.number }) : W.dispatchNow}
      >
        <div className="space-y-3">
          <p className="text-sm text-ink-muted">{W.dispatchNowHint}</p>
          <Textarea label={W.dispatchNowReason} value={reason} maxLength={300} autoGrow onChange={(e) => setReason(e.target.value)} />
          {err && <Alert tone="error">{err}</Alert>}
          <FormActions
            onSave={() => void dispatchNow()}
            onCancel={() => setDispatchFor(null)}
            busy={busy}
            saveLabel={W.dispatchNow}
          />
        </div>
      </Modal>

      <Modal
        open={swapTarget !== null}
        onClose={() => setSwapTarget(null)}
        title={swapTarget ? fill(W.changeDriverTitle, { n: swapTarget.number }) : W.changeDriver}
      >
        <div className="space-y-3">
          <p className="text-sm text-ink-muted">{W.changeDriverHint}</p>
          <Textarea label={W.changeDriverReason} value={reason} maxLength={300} autoGrow onChange={(e) => setReason(e.target.value)} />
          {err && <Alert tone="error">{err}</Alert>}
          <FormActions
            onSave={() => void releaseDriver()}
            onCancel={() => setSwapTarget(null)}
            busy={busy}
            saveLabel={W.changeDriverSave}
          />
        </div>
      </Modal>

      {swapFor && (
        <AssignDialog
          orderId={swapFor.id}
          orderNumber={swapFor.number}
          swapFrom={swapFor.driver_name ?? ""}
          onClose={() => setSwapFor(null)}
          onDone={() => {
            setSwapFor(null);
            void load();
          }}
        />
      )}

      {assignFor && (
        <AssignDialog
          orderId={assignFor.id}
          orderNumber={assignFor.number}
          onClose={() => setAssignFor(null)}
          onDone={() => {
            setAssignFor(null);
            void load();
          }}
        />
      )}

      <Modal
        open={editFor !== null}
        onClose={() => setEditFor(null)}
        title={editFor ? fill(W.editOrderTitle, { n: editFor.number }) : W.editOrder}
      >
        <div className="space-y-3">
          {editFor && !editFor.pickup_merchant_id && (
            <>
              <Input
                label={editFor.wa_amanah ? W.senderName : W.storeName}
                value={form.store_name ?? ""}
                maxLength={120}
                onChange={(e) => setF("store_name")(e.target.value)}
              />
              <Input
                label={editFor.wa_amanah ? W.senderPhone : W.editStorePhone}
                value={form.store_phone ?? ""}
                dir="ltr"
                inputMode="tel"
                onChange={(e) => setF("store_phone")(e.target.value)}
              />
              <Input
                label={W.editStoreAddress}
                value={form.store_address ?? ""}
                maxLength={300}
                onChange={(e) => setF("store_address")(e.target.value)}
              />
            </>
          )}
          {editFor && !editFor.wa_amanah && (
            <Textarea
              label={W.editDetails}
              value={form.details ?? ""}
              maxLength={1000}
              autoGrow
              onChange={(e) => setF("details")(e.target.value)}
            />
          )}
          <Input
            label={W.editRecipientName}
            value={form.recipient_name ?? ""}
            maxLength={120}
            onChange={(e) => setF("recipient_name")(e.target.value)}
          />
          <Textarea
            label={W.address}
            value={form.address_text ?? ""}
            maxLength={300}
            autoGrow
            onChange={(e) => setF("address_text")(e.target.value)}
          />
          <Textarea
            label={W.note}
            value={form.driver_note ?? ""}
            maxLength={500}
            autoGrow
            onChange={(e) => setF("driver_note")(e.target.value)}
          />
          <p className="text-xs text-ink-muted">{W.editHint}</p>
          {err && <Alert tone="error">{err}</Alert>}
          <FormActions
            onSave={() => void saveEdit()}
            onCancel={() => setEditFor(null)}
            busy={busy}
            saveLabel={W.editSave}
          />
        </div>
      </Modal>

      <Modal
        open={addrTarget !== null}
        onClose={() => setAddrTarget(null)}
        title={addrTarget ? fill(W.editAddressTitle, { n: addrTarget.number }) : W.editAddress}
      >
        <div className="space-y-3">
          <Textarea label={W.address} value={addrText} maxLength={300} autoGrow onChange={(e) => setAddrText(e.target.value)} />
          {err && <Alert tone="error">{err}</Alert>}
          <FormActions
            onSave={() => void saveAddress()}
            onCancel={() => setAddrTarget(null)}
            busy={busy}
            saveLabel={W.editAddressSave}
          />
        </div>
      </Modal>
    </AdminCard>
  );
}
