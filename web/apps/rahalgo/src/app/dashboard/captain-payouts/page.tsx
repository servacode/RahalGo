"use client";

/**
 * **قبضُ مستحقّات الكباتن** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — اليوميُّ يبقى حصّتَه بجيبه ويسلّم حصّةَ المنصّة،
 * والأسبوعيُّ والشهريُّ تدفع الإدارةُ لهم بيومٍ ثابت. هنا من حلّ موعدُه، وزرُّ «خلص» يحوّل الكلَّ ليوميّ.
 *
 * المبلغُ المعروضُ هو المُرسَل — والخادمُ يردّ إن تغيّر. والأزرارُ بقدرات الخادم (`useCanCall`).
 */

import Link from "next/link";
import { useState } from "react";
import { getMessages, defaultLocale, fmtDateTime, fmtMoney, errorText } from "@rahalgo/i18n";
import {
  AdminEmpty,
  Alert,
  Badge,
  Button,
  Chips,
  PageContainer,
  LoadingState,
  ReloadState,
  useLiveData,
  IconCash,
  IconPhone,
  IconSuccess,
} from "@rahalgo/ui";
import { api } from "@/lib/api";
import { useCanCall } from "@/lib/policy";
import { PageHero } from "@/components/admin/PageHero";
import { Tile } from "@/components/admin/DashParts";

const T = getMessages(defaultLocale).admin.captainPayouts;

type Method = "cash" | "transfer";

interface Due {
  driver_id: string;
  name: string;
  phone: string;
  cycle: "weekly" | "monthly";
  due_date: string;
  overdue: boolean;
  amount: number;
  last_paid_at: string | null;
  open_request?: string;
}

interface Payouts {
  today: string;
  weekly_due: string;
  monthly_due: string;
  counts: { daily: number; weekly: number; monthly: number };
  due: Due[];
  total: number;
}

function newKey(): string {
  return typeof crypto !== "undefined" && "randomUUID" in crypto
    ? crypto.randomUUID()
    : `cp-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

const fill = (s: string, vars: Record<string, string>) =>
  Object.entries(vars).reduce((acc, [k, v]) => acc.replace(`{${k}}`, v), s);

export default function CaptainPayoutsPage() {
  const canCall = useCanCall();
  const canPay = canCall("POST", "/captain-payouts/{id}/paid");
  const canAllDaily = canCall("POST", "/captain-payouts/all-daily");
  const [openId, setOpenId] = useState("");
  const [method, setMethod] = useState<Method | "">("");
  const [idemKey, setIdemKey] = useState(newKey);
  const [busyId, setBusyId] = useState("");
  const [askAll, setAskAll] = useState(false);
  const [msg, setMsg] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  const list = useLiveData<Payouts>(() => api<Payouts>("/api/v1/admin/captain-payouts"), ["wallet"], []);
  const data = list.data;

  function open(id: string) {
    setOpenId(id);
    setMethod("");
    setIdemKey(newKey());
    setMsg(null);
  }

  function errMsg(e: unknown): string {
    const code = (e as { body?: { code?: string } })?.body?.code ?? "";
    if (code === "payout_amount_changed") return T.errAmountChanged;
    if (code === "payout_pending") return T.errPending;
    if (code === "cycle_payout_nothing") return T.errNothing;
    return errorText(e);
  }

  async function pay(r: Due) {
    if (busyId || !method) return;
    setBusyId(r.driver_id);
    setMsg(null);
    try {
      await api(`/api/v1/admin/captain-payouts/${r.driver_id}/paid`, {
        method: "POST",
        headers: { "Idempotency-Key": idemKey },
        body: JSON.stringify({ amount: r.amount, method }),
      });
      setMsg({ tone: "success", text: T.paidDone });
      setOpenId("");
      list.reload();
    } catch (e) {
      setMsg({ tone: "error", text: errMsg(e) });
      setIdemKey(newKey());
    } finally {
      setBusyId("");
    }
  }

  async function allDaily() {
    if (busyId) return;
    setBusyId("all");
    setMsg(null);
    try {
      const r = await api<{ switched: number }>("/api/v1/admin/captain-payouts/all-daily", {
        method: "POST",
        headers: { "Idempotency-Key": newKey() },
        body: JSON.stringify({ confirm: true }),
      });
      setMsg({ tone: "success", text: fill(T.allDailyDone, { n: String(r.switched) }) });
      setAskAll(false);
      list.reload();
    } catch (e) {
      setMsg({ tone: "error", text: errorText(e) });
    } finally {
      setBusyId("");
    }
  }

  const rows = [...(data?.due ?? [])].sort((a, b) => Number(b.overdue) - Number(a.overdue));
  const count = (n: number) => fill(T.captainsCount, { n: String(n) });

  return (
    <PageContainer>
      <PageHero icon={IconCash} title={T.title} />
      <p className="mb-3 text-sm text-ink-muted">{T.intro}</p>
      {msg && (
        <Alert tone={msg.tone} className="mb-4" onDismiss={() => setMsg(null)}>
          {msg.text}
        </Alert>
      )}

      {list.error && !data ? (
        <section className="surface">
          <ReloadState onRetry={list.reload} label={T.loadError} />
        </section>
      ) : !data ? (
        <LoadingState />
      ) : (
        <>
          <div className="mb-2 grid grid-cols-1 gap-2 sm:grid-cols-3">
            <Tile icon={IconCash} label={T.countDaily} value={String(data.counts.daily)} sub={count(data.counts.daily)} tone="muted" />
            <Tile icon={IconCash} label={T.countWeekly} value={String(data.counts.weekly)} sub={count(data.counts.weekly)} tone="muted" />
            <Tile icon={IconCash} label={T.countMonthly} value={String(data.counts.monthly)} sub={count(data.counts.monthly)} tone="muted" />
          </div>
          <p className="mb-4 text-sm text-ink-muted">
            {fill(T.nextWeekly, { date: data.weekly_due })} · {fill(T.nextMonthly, { date: data.monthly_due })}
          </p>

          <h2 className="heading-section mb-2">{T.dueTitle}</h2>
          {rows.length === 0 ? (
            <AdminEmpty icon={IconSuccess} title={T.empty} />
          ) : (
            <ul className="grid grid-cols-1 gap-3 lg:grid-cols-2">
              {rows.map((r) => (
                <li key={r.driver_id} className="surface flex flex-col gap-3 p-4">
                  <div className="flex items-start gap-3">
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center gap-1.5">
                        <Badge variant={r.overdue ? "danger" : "warning"}>{r.overdue ? T.overdue : T.today}</Badge>
                        <Badge variant="neutral">{r.cycle === "weekly" ? T.cycleWeekly : T.cycleMonthly}</Badge>
                      </span>
                      <span className="mt-1 block truncate font-bold">{r.name || r.phone}</span>
                      {r.phone && (
                        <a dir="ltr" className="inline-flex items-center gap-1 text-sm underline" href={`tel:${r.phone}`}>
                          <IconPhone size={13} />
                          {r.phone}
                        </a>
                      )}
                    </span>
                    <span className="shrink-0 text-end">
                      <span className="block text-xs text-ink-muted">{T.amount}</span>
                      <span className="figure block">{fmtMoney(r.amount)}</span>
                    </span>
                  </div>
                  <p className="text-sm text-ink-muted">
                    {fill(T.dueOn, { date: r.due_date })} ·{" "}
                    {r.last_paid_at ? fill(T.lastPaid, { t: fmtDateTime(r.last_paid_at) }) : T.neverPaid}
                  </p>

                  {r.open_request ? (
                    <Alert tone="warning">
                      {T.openRequest}{" "}
                      <Link href="/dashboard/payouts" className="font-bold underline">
                        {T.openRequestLink}
                      </Link>
                    </Alert>
                  ) : (
                    canPay &&
                    (openId === r.driver_id ? (
                      <div className="flex flex-col gap-2 border-t border-line-soft pt-3">
                        <p className="text-sm font-bold">{T.pickMethod}</p>
                        <Chips
                          items={[
                            { id: "cash", label: T.methodCash },
                            { id: "transfer", label: T.methodTransfer },
                          ]}
                          value={method}
                          onChange={(v) => setMethod(v as Method)}
                          wrap
                        />
                        <div className="grid grid-cols-2 gap-2">
                          <Button disabled={!method || !!busyId} onClick={() => void pay(r)}>
                            {T.confirmPaid}
                          </Button>
                          <Button variant="secondary" disabled={!!busyId} onClick={() => setOpenId("")}>
                            {T.cancel}
                          </Button>
                        </div>
                      </div>
                    ) : (
                      <div className="mt-auto border-t border-line-soft pt-3">
                        <Button className="w-full" disabled={!!busyId} onClick={() => open(r.driver_id)}>
                          {T.paid}
                        </Button>
                      </div>
                    ))
                  )}
                </li>
              ))}
            </ul>
          )}

          {canAllDaily && (
            <section className="surface mt-6 flex flex-col gap-3 p-4">
              <h2 className="heading-section">{T.allDailyTitle}</h2>
              <p className="text-sm text-ink-muted">{T.allDailyHint}</p>
              {askAll ? (
                <>
                  <Alert tone="warning">{T.allDailyWarn}</Alert>
                  <div className="grid grid-cols-2 gap-2">
                    <Button variant="danger" disabled={!!busyId} onClick={() => void allDaily()}>
                      {T.allDailyConfirm}
                    </Button>
                    <Button variant="secondary" disabled={!!busyId} onClick={() => setAskAll(false)}>
                      {T.cancel}
                    </Button>
                  </div>
                </>
              ) : (
                <Button variant="secondary" onClick={() => setAskAll(true)}>
                  {T.allDailyAsk}
                </Button>
              )}
            </section>
          )}
        </>
      )}
    </PageContainer>
  );
}
