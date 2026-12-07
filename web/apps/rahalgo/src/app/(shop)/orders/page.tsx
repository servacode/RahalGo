"use client";

/**
 * ══════════════════════════════════════════════════════════════════════
 * **طلباتي — الجاريةُ والمنتهية، وحالُها يتحدّث وحدَه**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **والتحديثُ بالنداء كلَّ خمسَ عشرةَ ثانية** ما دامت الصفحةُ ظاهرة —
 * **ولا بثَّ حيّاً للزبون على الويب بعد** (المرحلة الثانية). **ومن أخفى
 * التبويبَ لا يُستنزف رصيدُ بياناته.**
 */

import { useCallback, useEffect, useState } from "react";
import { getMessages, defaultLocale, errorText, fmtNum } from "@rahalgo/i18n";
import { Button, ButtonLink, Confirm, EmptyState, LoadingState, ReloadState, ScreenTitle, IconOrder } from "@rahalgo/ui";
import { Segmented } from "@/components/customer/kit";
import { api } from "@/lib/api";
import { fill } from "@/lib/customer/texts";
import { useAuth } from "@/lib/auth";
import { ENDED, type MyOrder, type MyOrdersPage } from "@/lib/customer/types";
import { OrderSummary } from "@/components/customer/OrderSummary";
import { NeedLogin } from "@/components/customer/NeedLogin";
import { DropoffFix, pendingDropoffFix } from "@/components/customer/DropoffFix";
import { useShopToast } from "@/components/customer/toast";

const m = getMessages(defaultLocale);
const O = m.shop.orders;
const EVERY_MS = 15_000;
const PER_PAGE = 30;

export default function OrdersPage() {
  const { user, loading } = useAuth();
  const toast = useShopToast();
  const [tab, setTab] = useState<"open" | "history">("open");
  const [orders, setOrders] = useState<MyOrder[] | null>(null);
  const [total, setTotal] = useState(0);
  const [pages, setPages] = useState(1);
  const [error, setError] = useState("");
  const [more, setMore] = useState(false);
  /* **مسحُ السجلّ من عند الزبون** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — طلبٌ بعينه أو الكلّ، بعد «متأكد؟». */
  const [ask, setAsk] = useState<{ id: string } | "all" | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    (upTo: number) => {
      if (!user) return;
      Promise.all(
        Array.from({ length: upTo }, (_, i) =>
          api<MyOrdersPage>(`/api/v1/my/orders?open_only=false&page=${i + 1}&per_page=${PER_PAGE}`),
        ),
      )
        .then((all) => {
          const seen = new Set<string>();
          const list: MyOrder[] = [];
          for (const p of all) for (const o of p.orders ?? []) if (!seen.has(o.id) && seen.add(o.id)) list.push(o);
          setOrders(list);
          setTotal(all[0]?.total ?? list.length);
          setError("");
        })
        .catch((err) => setError(errorText(err)))
        .finally(() => setMore(false));
    },
    [user],
  );

  useEffect(() => {
    load(pages);
    const t = setInterval(() => {
      if (document.visibilityState === "visible") load(pages);
    }, EVERY_MS);
    return () => clearInterval(t);
  }, [load, pages]);

  const hide = async () => {
    if (!ask) return;
    setBusy(true);
    try {
      if (ask === "all") await api("/api/v1/my/orders/hide-finished", { method: "POST" });
      else await api(`/api/v1/my/orders/${ask.id}/hide`, { method: "POST" });
      setAsk(null);
      toast(O.hiddenDone);
      load(pages);
    } catch (err) {
      setAsk(null);
      toast(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  if (loading) return <LoadingState variant="list" rows={3} />;
  if (!user) return <NeedLogin />;

  const open = (orders ?? []).filter((o) => !ENDED.has(o.status));
  const history = (orders ?? []).filter((o) => ENDED.has(o.status));
  const list = tab === "open" ? open : history;
  // **والسجلُّ بعدده، و«+» حين بقيت صفحات** (مرآةُ `ord_tab_history` في التطبيق).
  const hasMore = !!orders && orders.length < total;
  // **«هل هذا عنوانك الصحيح؟» فوق القائمة** — كما يرفعها التطبيقُ من «طلباتي» (٢٠٢٦-١١-١٥).
  const fix = pendingDropoffFix(orders);

  return (
    <div className="flex flex-col gap-4">
      <ScreenTitle title={O.title} actions={<span className="text-caption text-ink-muted">{O.live}</span>} />
      {fix && <DropoffFix key={fix.id} order={fix} onDone={() => load(pages)} onMessage={(t) => toast(t)} />}
      {/* مفتاحٌ بنصفَين متساويَين (مرآةُ `SegmentedControl`) — والعدّادُ في نصّ الخيار. */}
      <Segmented<"open" | "history">
        label={O.title}
        items={[
          { id: "open", label: `${O.open} (${fmtNum(open.length)})` },
          hasMore
            ? { id: "history", label: fill(O.historyMore, { n: fmtNum(history.length) }) }
            : { id: "history", label: `${O.history} (${fmtNum(history.length)})` },
        ]}
        value={tab}
        onChange={setTab}
      />
      {error && !orders ? (
        <ReloadState label={error} onRetry={() => load(pages)} />
      ) : orders === null ? (
        <LoadingState variant="list" rows={3} />
      ) : list.length === 0 ? (
        <EmptyState
          icon={IconOrder}
          title={tab === "open" ? O.noneOpen : O.noneHistory}
          action={
            tab === "open" ? (
              <ButtonLink href="/shop" className="min-h-12">
                {O.browse}
              </ButtonLink>
            ) : undefined
          }
        />
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          {list.map((o) => (
            <OrderSummary key={o.id} order={o} onHide={(id) => setAsk({ id })} />
          ))}
        </div>
      )}
      {tab === "history" && history.length > 0 && (
        <Button variant="secondary" className="mx-auto" onClick={() => setAsk("all")}>
          {O.clearAll}
        </Button>
      )}
      <Confirm
        open={ask !== null}
        title={O.hideTitle}
        body={ask === "all" ? O.hideAllBody : O.hideOneBody}
        confirmLabel={O.hideYes}
        busy={busy}
        onConfirm={hide}
        onCancel={() => setAsk(null)}
      />
      {hasMore && tab === "history" && (
        <Button
          variant="secondary"
          className="mx-auto"
          disabled={more}
          onClick={() => {
            setMore(true);
            setPages((p) => p + 1);
          }}
        >
          {O.loadMore}
        </Button>
      )}
    </div>
  );
}
