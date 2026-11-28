/**
 * **مين دفع وكيف** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كانت كروتُ السجلّ تقول «الدفع عند الاستلام» على كلّ
 * طلب، فطلبٌ دفعه المتجرُ من محفظته ظهر نقداً وظنّه المالكُ ضائعاً من كشف النقد.
 *
 * مصدرٌ واحدٌ لكرت السجلّ ولكشف نقد السائق — **عرضٌ فقط، لا يحسب مالاً.** القواعدُ من المحرّك:
 * «لدي توصيلة» يقرّرها `fee_payer` (`merchant` من محفظته · `merchant_cash` نقداً عند الاستلام ·
 * `recipient` نقداً عند التسليم — `orders/merchant_delivery.go`)، وغيرُها `wallet_paid` و`cash_due`.
 */
import { getMessages, defaultLocale, fmtMoney } from "@rahalgo/i18n";

const P = getMessages(defaultLocale).admin.ordersPage.payer;

export type PayerKey =
  | "cashCustomer"
  | "walletCustomer"
  | "mixedCustomer"
  | "deliveryWallet"
  | "merchantWallet"
  | "merchantCash"
  | "senderCash"
  | "recipientCash"
  | "recipientWallet"
  | "free";

export interface PayerInput {
  kind?: string;
  fee_payer?: string;
  /** **أمانةُ الواتساب بـ`merchant_cash`**: المرسِلُ دفع نقداً عند الاستلام (قرارُ المالك ٢٠٢٦-١١-٢٧). */
  origin?: string;
  wa_amanah?: boolean;
  payment_method?: string;
  /** **«التوصيل من المحفظة والباقي كاش»** (قرارُ المالك ٢٠٢٦-١١-٠٩). */
  wallet_scope?: string;
  wallet_paid?: number;
  cash_due?: number;
  free_waived?: number;
  /** **«ادفع الأجرة من محفظتي»** (قرارُ المالك ٢٠٢٦-١١-٢٨) — الطرفُ الآخر دفع الأجرةَ من محفظته؛ للوحة وحدَها. */
  party_fee_paid_at?: string | null;
}

export function payerOf(o: PayerInput): PayerKey {
  const w = o.wallet_paid ?? 0;
  const c = o.cash_due ?? 0;
  const free = (o.free_waived ?? 0) > 0;
  if (o.kind === "merchant_delivery") {
    if (free && w === 0 && c === 0) return "free";
    // **دفعها المستلمُ من محفظته** والكابتنُ لا يقبض شيئاً — وإن زاد المكتبُ الأجرةَ بعدها فالباقي نقد.
    if (o.party_fee_paid_at && w > 0 && c === 0) return "recipientWallet";
    if (o.fee_payer === "recipient") return "recipientCash";
    if (o.fee_payer === "merchant_cash") return o.origin === "whatsapp" && o.wa_amanah ? "senderCash" : "merchantCash";
    return "merchantWallet";
  }
  // **والخاصُّ قبل التسليم محفوظُه حجزٌ لا مدفوع** — فالنطاقُ يُقال باسمه لا بالأرقام وحدَها.
  if (o.wallet_scope === "delivery") return "deliveryWallet";
  if (w > 0 && c > 0) return "mixedCustomer";
  if (c > 0) return "cashCustomer";
  if (w > 0) return "walletCustomer";
  if (free) return "free";
  return o.payment_method === "wallet" ? "walletCustomer" : "cashCustomer";
}

/** **أيُّ الأربعة في ملخّص اليوم**: نقدٌ (أيًّا كان دافعُه) · محفظةُ الزبون · محفظةُ المتجر · مجاني. */
export type PayerGroup = "cash" | "customerWallet" | "merchantWallet" | "free";

export function payerGroup(k: PayerKey): PayerGroup {
  if (k === "walletCustomer" || k === "recipientWallet") return "customerWallet";
  if (k === "merchantWallet") return "merchantWallet";
  if (k === "free") return "free";
  return "cash";
}

export function payerLabel(o: PayerInput): string {
  const k = payerOf(o);
  if (k === "deliveryWallet") {
    return P.deliveryWallet.replace("{c}", fmtMoney(o.cash_due ?? 0));
  }
  if (k === "mixedCustomer") {
    return P.mixedCustomer.replace("{w}", fmtMoney(o.wallet_paid ?? 0)).replace("{c}", fmtMoney(o.cash_due ?? 0));
  }
  return P[k];
}

/** نقدٌ أم محفظة — للّون: النقدُ تحذيريّ، والمحفظةُ والمجانيّ هادئان. */
export function payerIsCash(k: PayerKey): boolean {
  return payerGroup(k) === "cash";
}

/** **نوعُ الطلب بلفظ اللوحة** — عاديّ · توصيل من المتجر · إحضار للمتجر · أمانة · مشتريات. */
export function orderKindLabel(o: { kind?: string; delivery_mode?: string; custom_mode?: string; origin?: string }): string {
  const OP = getMessages(defaultLocale).admin.ordersPage;
  // **«طلب واتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — كتبه المكتبُ من رسالة واتساب.
  if (o.origin === "whatsapp") return OP.kindWhatsApp;
  if (o.kind === "merchant_delivery") return o.delivery_mode === "fetch" ? OP.kindMdFetch : OP.kindMdSend;
  if (o.kind === "custom") return o.custom_mode === "amanah" ? OP.kindAmanah : OP.kindPurchase;
  return OP.kindStd;
}
