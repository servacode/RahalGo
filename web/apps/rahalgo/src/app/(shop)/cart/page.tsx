"use client";

/**
 * ══════════════════════════════════════════════════════════════════════
 * **سلّتي — مراجعةٌ ثمّ إرسال** (مرآةُ `CartScreen.kt`)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **والأرقامُ كلُّها من المحرّك** (`/public/quote`): المجموعُ وأجرةُ
 * التوصيل والإجماليّ — **ولا حسبةَ في المتصفّح**: رسمُ المنطقة يتبدّل من
 * اللوحة، وحسبةٌ محلّيّةٌ تفترق عمّا يُقيَّد.
 *
 * **ويُرسَل معها ما كان معروضاً** (`expected`) — **فإن تبدّل سعرٌ أو أجرةٌ
 * قيل للزبون قبل أن يُرسل** («تغيّرت بعض القيم منذ أن راجعتها»)، **ولا
 * يُرسَل حتّى يقرّ.**
 *
 * **والطلبُ يُنشأ مرّةً واحدةً مهما أُعيدت المحاولة** — مفتاحُ المحاولة
 * (`Idempotency-Key`) يبقى ما دام لم ينجح.
 */

import { freeSourceText } from "@/components/LoyaltyCards";
import Link from "next/link";
import { Fragment, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { getMessages, defaultLocale, errorText, fmtMoney, fmtNum } from "@rahalgo/i18n";
import {
  Alert,
  DualPrice,
  Button,
  ButtonLink,
  Confirm,
  EmptyState,
  Input,
  LoadingState,
  Modal,
  Money,
  Textarea,
  IconCart,
  IconDelete,
  IconAdd,
  IconMinus,
  IconStore,
  IconWallet,
  IconCash,
  SectionHeader,
} from "@rahalgo/ui";
import { api } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useCart, drinkRows, lineKey, linePayload, unitPrice, unitPriceUsd, MAX_DRINK } from "@/lib/customer/cart";
import { useCustomer } from "@/lib/customer/context";
import { attemptKey, clearAttempt, isDecided } from "@/lib/customer/storage";
import { markElsewhereLocal } from "@/lib/customer/live";
import { useShamcash } from "@/lib/customer/shamcash";
import { changeText, dollars, fill, serviceText } from "@/lib/customer/texts";
import type { CartChange, PromoPreview, Quote } from "@/lib/customer/types";
import { AddressChip, AddressSheet } from "@/components/customer/AddressSheet";
import { ShopPic } from "@/components/customer/ShopPic";
import { DrinkThumb } from "@/components/customer/DrinkThumb";
import { AvailabilityNotice, useOrderingState } from "@/components/customer/ServiceNotices";
import { useShopToast } from "@/components/customer/toast";
import { OUTLINE_CARD, StickyActionBar } from "@/components/customer/kit";
import { TipChooser, tipOffered } from "@/components/customer/TipChooser";

const m = getMessages(defaultLocale);
const C = m.shop.cart;
/** **سقفُ ملاحظة الطلب للمتجر** (قرارُ المالك ٢٠٢٦-١١-١١) — توأمُ `CartViewModel.NOTES_MAX`. والمحرّكُ يقبل حتّى ٥٠٠. */
const NOTES_MAX = 200;
const ORDER_SLOT = "order";

/** **أمتّصلٌ بالشبكة؟** — مرآةُ `Net.online`: لا يُرسَل طلبٌ بلا شبكة، ويُقال السببُ تحت. */
function useOnline(): boolean {
  const [online, setOnline] = useState(true);
  useEffect(() => {
    const sync = () => setOnline(navigator.onLine);
    sync();
    window.addEventListener("online", sync);
    window.addEventListener("offline", sync);
    return () => {
      window.removeEventListener("online", sync);
      window.removeEventListener("offline", sync);
    };
  }, []);
  return online;
}

/** **بصمةُ ما عُرض** — ومنها يُعرف أنّ الزبونَ أقرّ القيمَ الحاليّة لا غيرَها. */
function fingerprint(q: Quote | null, lines: string, point: string, discount: number): string {
  return [point, q?.subtotal, q?.delivery_fee, q?.total, discount, q?.availability?.available ?? true, lines].join("|");
}

export default function CartPage() {
  const { user, loading } = useAuth();
  const cart = useCart();
  const { address, available, platform, reloadWallet } = useCustomer();
  const ordering = useOrderingState();
  const router = useRouter();
  const toast = useShopToast();

  const [pickAddr, setPickAddr] = useState(false);
  const [quote, setQuote] = useState<Quote | null>(null);
  const [quoteError, setQuoteError] = useState("");
  const [quoting, setQuoting] = useState(false);
  const [changes, setChanges] = useState<CartChange[]>([]);
  const [acked, setAcked] = useState("");
  const [promo, setPromo] = useState("");
  const [promoRes, setPromoRes] = useState<PromoPreview | null>(null);
  const [promoBusy, setPromoBusy] = useState(false);
  // **شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩): كاش · الكل · التوصيل والباقي كاش.
  const [scope, setScope] = useState<"none" | "full" | "delivery">("none");
  // **شام كاش عند الاستلام** — يُرسَل مع `wallet_scope: none` ولا يجتمع مع «الكل» من المحفظة.
  const [pod, setPod] = useState(false);
  const sham = useShamcash(!!user);
  const podOn = sham.info?.pay_on_delivery_enabled === true;
  const podChosen = pod && podOn;
  /** إكرامية الكابتن — تُصفَّر مع الكاش ولا تُرسَل إلا مع المحفظة. */
  const [tip, setTip] = useState(0);
  const [notes, setNotes] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [errorCode, setErrorCode] = useState("");
  const [uncertain, setUncertain] = useState(false);
  const [askClear, setAskClear] = useState(false);
  const online = useOnline();

  const point = address ? `${address.lat},${address.lng}` : "";
  const linesKey = cart.lines.map((l) => `${lineKey(l)}:${l.qty}`).join(",");
  const drinks = useMemo(() => drinkRows(cart.lines), [cart.lines]);
  /* **أصنافُ السلّة مجمّعةً بمتجرها** — بترتيب أوّل ظهورٍ لكلّ متجر. */
  const storeGroups = useMemo(() => {
    const out: { id: string; name: string; lines: typeof cart.lines }[] = [];
    for (const l of cart.lines) {
      const id = l.item.merchant_id ?? "";
      const name = l.item.merchant_name ?? "";
      const hit = out.find((g) => (id ? g.id === id : g.name === name));
      if (hit) hit.lines.push(l);
      else out.push({ id, name, lines: [l] });
    }
    return out;
  }, [cart.lines]);

  /* ── التسعيرة: تُطلب عند كلّ تبدّلٍ في السلّة أو العنوان ── */
  const requote = useCallback(
    (prev: Quote | null) => {
      if (!address || cart.lines.length === 0) {
        setQuote(null);
        return;
      }
      const expected: { lines: Record<string, number>; delivery_fee?: number } = { lines: {} };
      for (const l of cart.lines) expected.lines[l.item.id] = unitPrice(l);
      if (prev) expected.delivery_fee = prev.delivery_fee;
      setQuoting(true);
      api<Quote>("/api/v1/public/quote", {
        method: "POST",
        body: JSON.stringify({
          items: cart.lines.map(linePayload),
          lat: address.lat,
          lng: address.lng,
          expected,
        }),
      })
        .then((q) => {
          setQuote(q);
          setChanges(q.changes ?? []);
          setQuoteError("");
        })
        .catch((err) => setQuoteError(errorText(err)))
        .finally(() => setQuoting(false));
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [point, linesKey],
  );

  useEffect(() => {
    requote(quote);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [requote]);

  const cut = promoRes?.valid ? promoRes : null;
  const fee = quote ? (cut ? cut.delivery_fee : quote.delivery_fee) : 0;
  // **وسطرُ المتجر الثاني يبقى ولو انطبق كود** (مرآةُ `CartScreen.kt` ٢٠٢٦-١٠-٢٧).
  const extra = quote ? Math.min(Math.max(quote.sources_fee, 0), fee) : 0;
  // **وكودُ التوصيل المجاني وحدَه يُغني عن العرض** — كودُ حسمٍ عاديٌّ لا يمحو «مجاني».
  const freeCode = cut?.kind === "free_delivery";
  const waived = freeCode ? 0 : (quote?.free_waived ?? 0);
  // **وسلّةٌ موقوفةٌ (`blocked`) لا مجموعَ لها** — المحرّكُ يصفّرها عمداً، و«0 ل.س» يُقرأ سعراً (مرآةُ `CartScreen.kt`).
  const priced = quote && !quote.blocked ? quote : null;
  const payable = priced ? (cut ? Math.max(0, priced.subtotal + fee - cut.discount) : priced.total) : null;
  // **ثلاثُ طرق دفع** (قرارُ المالك ٢٠٢٦-١١-٢٠): كاش · التوصيل من المحفظة والباقي كاش (يظهر حين
  // يغطّي الرصيدُ الأجرة) · الكل من المحفظة (يظهر حين يغطّي الرصيدُ الإجماليَّ كلَّه) — مرآةُ `CartScreen.kt`.
  const deliveryPart = payable != null ? Math.min(fee, payable) : 0;
  const deliveryOk = payable != null && deliveryPart > 0 && available >= deliveryPart;
  const fullOk = payable != null && payable > 0 && available >= payable;
  const walletBlocked = !deliveryOk && !fullOk;

  useEffect(() => {
    if (scope === "delivery" && !deliveryOk) setScope("none");
    if (scope === "full" && !fullOk) setScope("none");
  }, [scope, deliveryOk, fullOk]);
  useEffect(() => {
    if (scope === "none" && tip !== 0) setTip(0);
  }, [scope, tip]);
  const tipOn = tipOffered(platform, scope);

  const fp = useMemo(() => fingerprint(quote, linesKey, point, cut?.discount ?? 0), [quote, linesKey, point, cut]);
  const canSubmit = changes.length === 0 || acked === fp;

  const applyPromo = async () => {
    const code = promo.trim();
    if (!code || !quote) return;
    setPromoBusy(true);
    try {
      const r = await api<PromoPreview>("/api/v1/promo/preview", {
        method: "POST",
        body: JSON.stringify({
          code,
          subtotal: quote.subtotal,
          delivery_fee: quote.delivery_fee,
          expected_discount: promoRes?.discount ?? null,
        }),
      });
      setPromoRes(r);
      if (r.changes?.length) setChanges((c) => [...c.filter((x) => x.type !== "promo_or_discount_changed"), ...(r.changes ?? [])]);
    } catch (err) {
      setPromoRes(null);
      setError(errorText(err));
    } finally {
      setPromoBusy(false);
    }
  };

  /* **«إنت هلق بعنوان التوصيل؟» قبل الإرسال** (قرارُ المالك ٢٠٢٦-١١-٢٤، مرآةُ `CartScreen.kt`) —
     ممكن يطلب لشخص تاني، و«لا» = لا موقع مباشر لهالطلب والكابتنُ بيمشي عالعنوان المكتوب. */
  const [askHere, setAskHere] = useState(false);
  const ask = () => {
    if (address && !busy) setAskHere(true);
  };

  const send = async (elsewhere: boolean) => {
    setAskHere(false);
    if (!address || busy) return;
    setBusy(true);
    setError("");
    setErrorCode("");
    try {
      const created = await api<{ id: string; number: number }>("/api/v1/orders", {
        method: "POST",
        headers: { "Idempotency-Key": attemptKey(ORDER_SLOT) },
        body: JSON.stringify({
          items: cart.lines.map(linePayload),
          address_text: address.address_text,
          lat: address.lat,
          lng: address.lng,
          payment_method: scope === "none" ? "cash" : "wallet",
          wallet_scope: scope,
          ...(podChosen ? { pay_shamcash: true } : {}),
          ...(tipOn && tip > 0 ? { tip } : {}),
          promo_code: cut ? promo.trim() : "",
          notes: notes.trim(),
        }),
      });
      clearAttempt(ORDER_SLOT);
      setUncertain(false);
      if (elsewhere && created?.id) {
        markElsewhereLocal(created.id);
        const mark = () =>
          api(`/api/v1/orders/${created.id}/elsewhere`, { method: "PUT", body: JSON.stringify({ elsewhere: true }) });
        mark().catch(() => setTimeout(() => mark().catch(() => undefined), 3000));
      }
      cart.clear();
      reloadWallet();
      toast(C.sent);
      router.push(created?.id ? `/orders/${created.id}` : "/orders");
    } catch (err) {
      if (isDecided(err)) {
        clearAttempt(ORDER_SLOT);
        setUncertain(false);
      } else {
        setUncertain(true);
      }
      setError(errorText(err));
      setErrorCode((err as { body?: { code?: string } })?.body?.code ?? "");
      requote(quote);
    } finally {
      setBusy(false);
    }
  };

  if (!cart.ready || loading) return <LoadingState variant="list" rows={3} />;

  if (cart.lines.length === 0) {
    return (
      <div className="flex flex-col gap-3">
        <h1 className="heading-page">{C.title}</h1>
        <EmptyState
          icon={IconCart}
          title={C.empty}
          action={
            <ButtonLink href="/shop" variant="secondary">
              {C.browse}
            </ButtonLink>
          }
        />
      </div>
    );
  }

  const av = quote?.availability;
  const blocked =
    !quote ||
    quote.out_of_zone ||
    quote.zone_closed ||
    quote.blocked === true ||
    quote.too_many_sources ||
    av?.available === false;
  // **ورقمٌ واحدٌ للحساب وعليه واتساب** (قرارُ المالك) — فإن لم يُضبط واتسابٌ منفصلٌ فرقمُ الدعم.
  const wa = ((platform?.social.whatsapp ?? "").trim() || (platform?.support_phone ?? "")).replace(/\D/g, "");
  const closedNow =
    !ordering.open ||
    quote?.out_of_zone === true ||
    quote?.zone_closed === true ||
    quote?.blocked === true ||
    av?.available === false;
  // ══ **والصنفُ الذي يمنع الإرسالَ يُعلَّم في سطره** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — مرآةُ `badLines`
  //    في `CartScreen.kt`: كانت «انظر السبب في الأعلى» ولا سببَ ظاهر. والمحرّكُ يسمّي الصنفَ في `changes`. ══
  const badLines = new Map<string, CartChange>();
  for (const c of changes) {
    if (c.type === "product_unavailable" || c.type === "product_removed" || c.type === "quantity_invalid") {
      badLines.set(c.menu_item_id, c);
    }
  }
  const lineProblem = (c: CartChange): string =>
    c.type === "quantity_invalid" ? C.lineQtyInvalid : c.option ? fill(C.lineOptionUnavailable, { option: c.option }) : C.lineUnavailable;
  // **سببُ تعطيل الإرسال يُسمّى في الشريط نفسِه** — مرآةُ `why` في `CartScreen.kt`، لا «انظر في الأعلى».
  const closedWhy = (): string => {
    if (badLines.size > 0) return badLines.size === 1 ? C.whyUnavailable : fill(C.whyUnavailableMany, { n: fmtNum(badLines.size) });
    if (!ordering.open) return ordering.text;
    if (av && !av.available) return serviceText(av.reason, av.message, av.next_available_at);
    if (quote?.out_of_zone) return C.outOfZone;
    if (quote?.zone_closed) return serviceText("zone_closed_now", "", quote.next_available_at);
    return C.whyBlocked;
  };
  const why = busy
    ? ""
    : !address
      ? C.whyAddress
      : !online
        ? C.whyOffline
        : closedNow || badLines.size > 0
          ? closedWhy()
          : quote?.too_many_sources
            ? quote.max_sources <= 1
              ? C.tooManyOne
              : fill(C.tooMany, { n: fmtNum(quote.max_sources) })
            : !quote
              ? C.whyPricing
              : !canSubmit
                ? C.whyReview
                : "";

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] lg:items-start">
        <section className="flex flex-col gap-3">
          <h1 className="heading-page">{C.title}</h1>
          {/* ══ **الأصنافُ كلُّها أوّلاً، ثمّ المشروباتُ مجموعةً تحتها** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — المشروبُ
              نفسُه من أكثر من صنفٍ سطرٌ واحدٌ بعدده المجموع: «+» و«−» لأوّل صنفٍ هو معه، والحذفُ من كلّها.
              **والسعرُ في عمودٍ واحدٍ ثابتٍ آخرَ السطر** لكلّ الأسطر، والعدّادُ والحذفُ قبله. ══ */}
          <div className="overflow-hidden rounded-rg-lg border border-line bg-surface">
          <ul className="divide-y divide-line-soft xl:grid xl:grid-cols-2 xl:divide-y-0 xl:[&>li]:border-b xl:[&>li]:border-line-soft">
            {/* **اسمُ المتجر فوق أصنافه** (قرارُ المالك ٢٠٢٦-١١-١١) — والسلّةُ بأكثر من متجرٍ تُجمَّع أصنافُها
                تحت كلّ متجر بترتيب دخولها. (ولا شعارَ: صنفُ السلّة لا يحمله.) */}
            {storeGroups.map((g, gi) => (
              <Fragment key={g.id || `g${gi}`}>
                {g.name && (
                  <li className="flex items-center justify-between gap-3 px-4 py-3 xl:col-span-2">
                    <span className="flex min-w-0 items-center gap-2 font-bold">
                      <IconStore size={18} className="shrink-0 text-accent-text" />
                      <span className="truncate">{g.name}</span>
                    </span>
                    {g.id && (
                      <Link href={`/stores/${g.id}`} className="shrink-0 text-sm font-bold text-accent-text">
                        {C.addMore}
                      </Link>
                    )}
                  </li>
                )}
            {g.lines.map((l) => {
              const k = lineKey(l);
              const bad = badLines.get(l.item.id);
              return (
                <li key={k} className={`p-3 ${bad ? "bg-danger-tint" : ""}`}>
                  <CartRow
                    media={
                      <ShopPic src={l.item.image_thumb_url ?? l.item.image_url} name={l.item.name} icon="food" iconSize={22} className="h-14 w-14 shrink-0 rounded-control" />
                    }
                    price={unitPrice(l) * l.qty}
                    usd={unitPriceUsd(l) != null ? (unitPriceUsd(l) ?? 0) * l.qty : null}
                    qty={l.qty}
                    onLess={() => cart.setQty(k, l.qty - 1)}
                    onMore={() => cart.setQty(k, l.qty + 1)}
                    onRemove={() => cart.setQty(k, 0)}
                  >
                    <p className="line-clamp-2 text-card-title">{l.item.name}</p>
                    {l.options.length > 0 && (
                      <p className="truncate text-xs text-ink-muted">{l.options.map((o) => o.name).join(m.common.listSep)}</p>
                    )}
                    {/* **وسعرُ الحبّة تحت الاسم** (قرارُ المالك ٢٠٢٦-١١-١١) — والمجموعُ في آخر السطر. */}
                    <p className="text-xs text-ink-muted">{fill(C.unitPrice, { price: fmtMoney(unitPrice(l)) })}</p>
                    {bad && <p className="text-xs font-bold text-danger">{lineProblem(bad)}</p>}
                  </CartRow>
                </li>
              );
            })}
              </Fragment>
            ))}
            {drinks.map((d) => {
              const room = d.refs.find((r) => r.qty < MAX_DRINK);
              const first = d.refs[0];
              return (
                <li key={`drink-${d.name}`} className="p-3" data-testid="cart-drink">
                  <CartRow
                    media={
                      <span className="flex h-14 w-14 shrink-0 items-center justify-center">
                        <DrinkThumb url={d.thumb} />
                      </span>
                    }
                    price={d.total}
                    qty={d.qty}
                    onLess={() => first && cart.setDrinkQty(first.key, first.optionId, first.qty - 1)}
                    onMore={() => room && cart.setDrinkQty(room.key, room.optionId, room.qty + 1)}
                    moreDisabled={!room}
                    onRemove={() => cart.removeDrink(d.name)}
                  >
                    <p className="line-clamp-2 text-card-title">{d.name}</p>
                  </CartRow>
                </li>
              );
            })}
          </ul>
          </div>
          {/* **زرٌّ واضحٌ بأيقونة سلّة المهملات تحت الأصناف مباشرةً** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — لا رابطٌ نصّيّ. */}
          {/* **«إفراغ السلة» فعلٌ هادئ** (تدقيق D13): نصٌّ رماديٌّ لا زرٌّ أحمرُ مؤطَّر، ولا يظهر مع سطرٍ واحد (سلّةُ سطره تكفي). */}
          {cart.lines.length + drinks.length > 1 && (
            <button
              type="button"
              onClick={() => setAskClear(true)}
              className="flex w-fit items-center gap-1.5 rounded-control px-2 py-1.5 text-sm text-ink-muted transition-colors hover:bg-row-hover hover:text-danger"
            >
              <IconDelete size={14} />
              {C.clear}
            </button>
          )}
          {/* **وإفراغُ السلّة يُسأل قبله** — ضغطةٌ غلطٌ تطيّر سلّةً كاملة. */}
          <Confirm
            open={askClear}
            title={C.clearTitle}
            body={C.clearBody}
            confirmLabel={C.clearYes}
            onCancel={() => setAskClear(false)}
            onConfirm={() => {
              setAskClear(false);
              cart.clear();
            }}
          />
          {user && (
            <>
              <AddressChip onOpen={() => setPickAddr(true)} />
              <SectionHeader title={C.payment} />
              <div className={`${OUTLINE_CARD} flex flex-col gap-3`}>
                {/* **سطرٌ واحدٌ حين لا تكفي المحفظة — لا خيارٌ مطفأٌ ولا «رصيدك لا يكفي»** (قرارُ المالك ٢٠٢٦-١٠-٣٠). */}
                {walletBlocked && !podOn ? (
                  <div className="shop-opt" data-on="true">
                    <span className="shop-opt-ic">
                      <IconCash size={20} />
                    </span>
                    <b className="min-w-0 flex-1">{m.shop.orders.payCashOnly}</b>
                    <i aria-hidden className="shop-opt-dot" />
                  </div>
                ) : (
                  <div role="radiogroup" aria-label={C.payment} className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    {fullOk && (
                      <button
                        type="button"
                        id="pay-wallet-full"
                        role="radio"
                        aria-checked={scope === "full"}
                        data-on={scope === "full"}
                        onClick={() => {
                          setScope("full");
                          setPod(false);
                        }}
                        className="shop-opt"
                      >
                        <span className="shop-opt-ic">
                          <IconWallet size={20} />
                        </span>
                        <span className="min-w-0 flex-1">
                          <b className="block">{C.walletFull}</b>
                          <span className="block text-xs text-ink-muted">{fill(C.walletBalance, { amount: fmtMoney(available) })}</span>
                        </span>
                        <i aria-hidden className="shop-opt-dot" />
                      </button>
                    )}
                    {deliveryOk && payable != null && (
                      <button
                        type="button"
                        id="pay-wallet-delivery"
                        role="radio"
                        aria-checked={scope === "delivery"}
                        data-on={scope === "delivery"}
                        onClick={() => {
                          setScope("delivery");
                          setPod(false);
                        }}
                        className="shop-opt"
                      >
                        <span className="shop-opt-ic">
                          <IconWallet size={20} />
                        </span>
                        <span className="min-w-0 flex-1">
                          <b className="block">{C.walletDelivery}</b>
                          <span className="block text-xs text-ink-muted">
                            {fill(C.walletDeliveryHint, { fee: fmtMoney(deliveryPart), rest: fmtMoney(payable - deliveryPart) })}
                          </span>
                        </span>
                        <i aria-hidden className="shop-opt-dot" />
                      </button>
                    )}
                    <button
                      type="button"
                      id="pay-cash"
                      role="radio"
                      aria-checked={scope === "none" && !podChosen}
                      data-on={scope === "none" && !podChosen}
                      onClick={() => {
                        setScope("none");
                        setPod(false);
                      }}
                      className="shop-opt"
                    >
                      <span className="shop-opt-ic">
                        <IconCash size={20} />
                      </span>
                      <span className="min-w-0 flex-1">
                        <b className="block">{C.cash}</b>
                      </span>
                      <i aria-hidden className="shop-opt-dot" />
                    </button>
                    {podOn && (
                      <button
                        type="button"
                        id="pay-shamcash"
                        role="radio"
                        aria-checked={podChosen}
                        data-on={podChosen}
                        onClick={() => {
                          setScope("none");
                          setPod(true);
                        }}
                        className="shop-opt"
                      >
                        <span className="shop-opt-ic">
                          <IconWallet size={20} />
                        </span>
                        <span className="min-w-0 flex-1">
                          <b className="block">{C.shamcashPod}</b>
                          <span className="block text-xs text-ink-muted">{C.shamcashPodHint}</span>
                        </span>
                        <i aria-hidden className="shop-opt-dot" />
                      </button>
                    )}
                  </div>
                )}
              </div>
              {tipOn && (
                <div className={OUTLINE_CARD}>
                  <TipChooser value={tip} onChange={setTip} disabled={busy} />
                </div>
              )}
              <div className={OUTLINE_CARD}>
                <Textarea
                  id="notes"
                  label={C.notes}
                  placeholder={C.notesHint}
                  value={notes}
                  maxLength={NOTES_MAX}
                  onChange={(e) => setNotes(e.target.value.slice(0, NOTES_MAX))}
                  rows={2}
                />
              </div>
            </>
          )}
        </section>

        <aside className="flex flex-col gap-3 lg:sticky lg:top-24">
          {!user ? (
            <div className={`${OUTLINE_CARD} flex flex-col gap-3`}>
              <p className="text-sm">{C.needLogin}</p>
              <ButtonLink href="/login?next=/cart" className="w-full py-3">
                {C.login}
              </ButtonLink>
            </div>
          ) : (
            <>
              <div className={`${OUTLINE_CARD} flex flex-col gap-3`}>
                <div className="flex items-end gap-2">
                  <Input
                    id="promo"
                    label={C.promo}
                    dir="ltr"
                    value={promo}
                    onChange={(e) => {
                      setPromo(e.target.value);
                      setPromoRes(null);
                    }}
                    wrapperClassName="flex-1"
                  />
                  <Button variant="secondary" onClick={applyPromo} disabled={promoBusy || !promo.trim() || !quote}>
                    {C.promoApply}
                  </Button>
                </div>
                {promoRes && (
                  <p className={`text-xs ${promoRes.valid ? "text-success" : "text-danger"}`}>
                    {promoRes.valid
                      ? promoRes.kind === "free_delivery" && promoRes.discount === 0
                        ? C.promoFree
                        : fill(C.promoOk, { amount: fmtMoney(promoRes.discount) })
                      : promoRes.reason
                        ? serviceText(promoRes.reason)
                        : C.promoBad}
                  </p>
                )}

              </div>
            </>
          )}

          <SectionHeader title={C.summary} />
          <div className={`${OUTLINE_CARD} flex flex-col gap-2 text-sm`}>
            <div className="flex justify-between">
              <span className="text-ink-muted">{C.subtotal}</span>
              {quote?.blocked ? <span>—</span> : <Money value={quote?.subtotal ?? cart.subtotal} />}
            </div>
            {!quote ? (
              <p className="text-xs text-ink-muted">{quoting ? C.quoting : C.needAddress}</p>
            ) : quote.blocked ? null : (
              <>
                <div className="flex justify-between">
                  <span className="text-ink-muted">{C.delivery}</span>
                  {/* **والتوصيلُ المجانيُّ يُقال لا يُصفَّر بصمت** (قرارُ المالك ٢٠٢٦-١٠-٢٦) — الأصلُ مشطوبٌ وبعده «مجاني». */}
                  {waived > 0 ? (
                    <span className="flex items-center gap-2">
                      <s className="text-xs text-ink-muted">
                        <Money value={fee - extra + waived} />
                      </s>
                      {fee - extra > 0 ? (
                        <Money value={fee - extra} />
                      ) : (
                        <span className="font-bold text-success">{m.shop.free.badge}</span>
                      )}
                    </span>
                  ) : (
                    <Money value={fee - extra} />
                  )}
                </div>
                {/* **وجائزةُ البطاقة تُسمّى** (٢٠٢٦-١١-٢٧) — كالتطبيق: «مجاناً — بطاقة رحّال غو» أو «— كرت اليوم». */}
                {waived > 0 && (quote.free_source === "stamp" || quote.free_source === "daily") && (
                  <p className="text-xs font-bold text-success">{freeSourceText(quote.free_source)}</p>
                )}
                {extra > 0 && (
                  <div className="flex justify-between">
                    <span className="text-ink-muted">{C.sourcesFee}</span>
                    <Money value={extra} />
                  </div>
                )}
                {cut && cut.discount > 0 && (
                  <div className="flex justify-between text-success">
                    <span>{C.discount}</span>
                    <span>
                      {"− "}
                      <Money value={cut.discount} />
                    </span>
                  </div>
                )}
                {(priced?.prize_discount ?? 0) > 0 && (
                  <div className="flex justify-between text-success">
                    <span>{m.shop.prizes.fromPrize}</span>
                    <span>
                      {"− "}
                      <Money value={priced?.prize_discount ?? 0} />
                    </span>
                  </div>
                )}
                {/* **والإكراميةُ سطرٌ بالملخّص** (مراجعةُ المحاكي ٢٠٢٦-١١-٢٥، مرآةُ التطبيق) — تنحجز وحدَها ولا تدخل الإجمالي. */}
                {tipOn && tip > 0 && (
                  <div className="flex justify-between">
                    <span>{m.shop.tip.line}</span>
                    <Money value={tip} />
                  </div>
                )}
                {/* **والإجماليُّ مرّةً واحدة — في الشريط الثابت جنب «أرسل الطلب»** (قرارُ المالك ٢٠٢٦-١٠-٣٠). */}
              </>
            )}
          </div>

          {/* **«أسعاره ممكن تتغيّر»** — تنبيهٌ إعلاميّ قبل التأكيد، لا يمسّ سعراً (قرارُ المالك ٢٠٢٦-١٢-٠٦). */}
          {cart.lines.some((l) => l.item.price_may_change) && (
            <Alert tone="warning">{m.shop.stores.priceMayChange}</Alert>
          )}

          {/* **على الحاسوب الزرُّ في الملخّص اللاصق** — وعلى الجوّال في الشريط السفليّ الثابت (نفسُ الحالة والنفسُ الفعل). */}
          {user && (
            <div className={`${OUTLINE_CARD} hidden flex-col gap-2 lg:flex`}>
              {why && <p className="line-clamp-3 text-caption text-danger">{why}</p>}
              <div className="flex items-center justify-between">
                <span className="text-sm text-ink-muted">{C.total}</span>
                {payable != null ? <Money value={payable} className="text-price-lg" /> : <p className="text-price-lg">—</p>}
              </div>
              <button
                type="button"
                className="shop-cta"
                onClick={ask}
                disabled={busy || !address || !online || !ordering.open || blocked || !canSubmit}
              >
                {busy ? C.sending : C.send}
              </button>
            </div>
          )}

          {quoteError && <Alert>{quoteError}</Alert>}
          {av && !av.available && <AvailabilityNotice av={av} address={address} />}
          {!av && quote?.out_of_zone && <Alert>{C.outOfZone}</Alert>}
          {!av && quote?.zone_closed && <Alert tone="warning">{serviceText("zone_closed_now", "", quote.next_available_at)}</Alert>}
          {quote?.too_many_sources && (
            <Alert>{quote.max_sources <= 1 ? C.tooManyOne : fill(C.tooMany, { n: fmtNum(quote.max_sources) })}</Alert>
          )}

          {changes.length > 0 && (
            <Alert tone="warning" title={C.reviewTitle}>
              <ul className="list-disc space-y-1 ps-4">
                {changes.map((c, i) => (
                  <li key={`${c.type}-${c.menu_item_id}-${i}`}>{changeText(c)}</li>
                ))}
              </ul>
              {!canSubmit && (
                <button type="button" onClick={() => setAcked(fp)} className="mt-2 inline-action">
                  {C.reviewCta}
                </button>
              )}
            </Alert>
          )}

          {error && (
            <Alert>
              {error}
              {errorCode === "cod_limit_exceeded" && wa && (
                <a
                  href={`https://wa.me/${wa}?text=${encodeURIComponent(C.codPrefill)}`}
                  target="_blank"
                  rel="noreferrer"
                  className="mt-1 block font-bold underline"
                >
                  {C.contactWhatsapp}
                </a>
              )}
              {errorCode === "whatsapp_required" && (
                <Link href="/account#whatsapp" className="mt-1 block font-bold underline">
                  {m.shop.custom.verifyNow}
                </Link>
              )}
            </Alert>
          )}
          {uncertain && (
            <Alert tone="warning">
              {C.uncertain}
              <button
                type="button"
                onClick={() => {
                  clearAttempt(ORDER_SLOT);
                  setUncertain(false);
                  setError("");
                }}
                className="mt-1 block font-bold underline"
              >
                {C.uncertainAck}
              </button>
            </Alert>
          )}
        </aside>
      </div>

      {/* ══ **الشريطُ الثابت — الإجماليُّ وزرُّ الإرسال وسببُ تعطيله** (مرآةُ `CartScreen.kt`) ══
          **كان الزرُّ آخرَ صفحةٍ طويلة، وإن كان معطّلاً لم يُعرف لماذا.** والإجماليُّ بمعادلة الملخّص حرفاً. */}
      {user && (
        <StickyActionBar aboveTabs className="lg:hidden">
          {why && <p className="line-clamp-3 text-caption text-danger">{why}</p>}
          <div className="flex items-center gap-rg-md">
            <div className="min-w-0 flex-1">
              <p className="text-caption text-ink-muted">{C.total}</p>
              {payable != null ? <Money value={payable} className="text-price-lg" /> : <p className="text-price-lg">—</p>}
            </div>
            <Button
              className="min-h-12 flex-1 text-base"
              onClick={ask}
              disabled={busy || !address || !online || !ordering.open || blocked || !canSubmit}
            >
              {busy ? C.sending : C.send}
            </Button>
          </div>
        </StickyActionBar>
      )}
      <AddressSheet open={pickAddr} onClose={() => setPickAddr(false)} />
      <Modal open={askHere} onClose={() => setAskHere(false)} title={C.hereTitle}>
        <p className="text-body text-ink-muted">{C.hereBody}</p>
        <div className="mt-4 flex flex-col gap-2">
          <Button className="min-h-12" onClick={() => void send(false)}>
            {C.hereYes}
          </Button>
          <Button variant="secondary" className="min-h-12" onClick={() => void send(true)}>
            {C.hereNo}
          </Button>
        </div>
      </Modal>
    </div>
  );
}

/**
 * **سطرُ السلّة — للصنف وللمشروب بالشكل نفسِه** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
 *
 * صورةٌ، ثمّ النصُّ، ثمّ «− n +» والحذف (تحت النصّ على الشاشة الضيّقة وقبل السعر على العريضة)،
 * **ثمّ السعرُ في صندوقٍ ثابتِ العرض آخرَ السطر** — فتصطفّ الأسعارُ كلُّها عموداً واحداً
 * لا تنزاح من سطرٍ لسطر.
 */
function CartRow({
  media,
  children,
  price,
  usd = null,
  qty,
  onLess,
  onMore,
  onRemove,
  moreDisabled = false,
}: {
  media: ReactNode;
  children: ReactNode;
  price: number;
  /** سطرٌ بالدولار: سعرٌ واحدٌ مزدوج (الدولار عريضٌ و«≈ ليرة» باهتة) بدل الليرة مرّتين. */
  usd?: number | null;
  qty: number;
  onLess: () => void;
  onMore: () => void;
  onRemove: () => void;
  moreDisabled?: boolean;
}) {
  /* **سطرٌ واحدٌ: الاسمُ والخيارُ والسعرُ الأكبرُ في عمود، والعدّادُ بجانبه** (تدقيق D13، ٢٠٢٦-١١-١١) —
     **ولا سلّةَ حذفٍ ثانية**: «−» نفسُه يصير سلّةً حمراءَ حين يبقى واحد. مرآةُ `LineControls` في التطبيق. */
  return (
    <div className="flex items-center gap-3">
      {media}
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="min-w-0">{children}</div>
        {usd != null ? (
          <DualPrice usd={usd} syp={price} className="text-price" />
        ) : (
          <Money value={price} className="block whitespace-nowrap text-price tabular-nums text-accent-text" />
        )}
      </div>
      <div className="flex shrink-0 items-center gap-0.5 rounded-control bg-field p-0.5">
        {qty <= 1 ? (
          <button
            type="button"
            aria-label={C.remove}
            onClick={onRemove}
            className="taparea flex h-8 w-8 items-center justify-center rounded-control text-danger hover:bg-row-hover"
          >
            <IconDelete size={14} />
          </button>
        ) : (
          <button
            type="button"
            aria-label={m.shop.item.minus}
            onClick={onLess}
            className="taparea flex h-8 w-8 items-center justify-center rounded-control hover:bg-row-hover"
          >
            <IconMinus size={14} />
          </button>
        )}
        <span className="min-w-6 text-center text-sm font-bold tabular-nums">{fmtNum(qty)}</span>
        <button
          type="button"
          aria-label={m.shop.item.plus}
          onClick={onMore}
          disabled={moreDisabled}
          className="taparea flex h-8 w-8 items-center justify-center rounded-control hover:bg-row-hover disabled:opacity-40"
        >
          <IconAdd size={14} />
        </button>
      </div>
    </div>
  );
}
