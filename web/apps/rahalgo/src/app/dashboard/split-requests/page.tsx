"use client";

/**
 * **طلباتُ «صاروا طلبين»** — الكابتنُ يطلب لمّا الطلبُ يصير من مكانين، **والأجرةُ لا تزيد حتّى تقبل
 * الإدارة** (قرارُ المالك ٢٠٢٦-١٢-٠٦). والزيادةُ رسمُ المتجر الإضافيّ من الإعدادات.
 *
 * المنتظرُ أوّلاً ككروت، وتبديلٌ لآخر ٧ أيّام. والكرتُ يقول الأجرةَ الآن وما تصيره بالقبول، **والأجرةُ
 * اليدويّةُ لا تتبدّل** فيُقال ذلك قبل الضغط. والأزرارُ بقدرة «تعديل الأجرة» نفسِها (`orders.intervene`).
 */

import { useState } from "react";
import { getMessages, defaultLocale, fmtDateTime, fmtMoney, fmtSince, errorText } from "@rahalgo/i18n";
import {
  AdminEmpty,
  Alert,
  Badge,
  Button,
  Chips,
  PageContainer,
  LoadingState,
  ReloadState,
  Textarea,
  useLiveData,
  IconHourglass,
  IconPhone,
  IconStatus,
  IconSuccess,
} from "@rahalgo/ui";
import { api } from "@/lib/api";
import { useCanCall } from "@/lib/policy";
import { PageHero } from "@/components/admin/PageHero";

const T = getMessages(defaultLocale).admin.splitRequests;

type Status = "pending" | "approved" | "rejected" | "cancelled";
type View = "pending" | "all";

interface Req {
  id: string;
  order_id: string;
  status: Status;
  extra: number;
  note?: string;
  created_at: string;
  decided_at?: string;
  number: number;
  origin: string;
  driver_name: string;
  driver_phone: string;
  fee: number;
  preview: number;
  fee_manual: boolean;
  decided_by?: string;
}

const variantOf = (s: Status) =>
  s === "pending" ? "warning" : s === "approved" ? "success" : s === "rejected" ? "danger" : "neutral";

export default function SplitRequestsPage() {
  const canCall = useCanCall();
  const canManage = canCall("POST", "/split-requests/{id}/approve");
  const [view, setView] = useState<View>("pending");
  const [busyId, setBusyId] = useState("");
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  const key = view;
  const list = useLiveData<{ key: string; requests: Req[] }>(
    async () => {
      const r = await api<{ requests: Req[] }>(`/api/v1/admin/split-requests?status=${view}`);
      return { requests: r.requests ?? [], key };
    },
    ["order"],
    [key],
  );
  const fresh = list.data && list.data.key === key ? list.data : null;
  const rows = fresh?.requests ?? [];

  async function decide(r: Req, action: "approve" | "reject") {
    if (busyId) return;
    setBusyId(r.id);
    setMsg(null);
    try {
      const note = (notes[r.id] ?? "").trim();
      await api(`/api/v1/admin/split-requests/${r.id}/${action}`, {
        method: "POST",
        body: JSON.stringify(note ? { note } : {}),
      });
      setMsg({ tone: "success", text: action === "approve" ? T.approved : T.rejected });
      list.reload();
    } catch (e) {
      setMsg({ tone: "error", text: errorText(e) });
    } finally {
      setBusyId("");
    }
  }

  const chips = [
    { id: "pending", label: T.viewPending },
    { id: "all", label: T.viewAll },
  ];

  return (
    <PageContainer>
      <PageHero icon={IconHourglass} title={T.title} />
      <p className="mb-3 text-sm text-ink-muted">{T.intro}</p>
      {msg && (
        <Alert tone={msg.tone} className="mb-4" onDismiss={() => setMsg(null)}>
          {msg.text}
        </Alert>
      )}
      <div className="mb-3">
        <Chips items={chips} value={view} onChange={(v) => setView(v as View)} wrap />
      </div>
      {list.error && !fresh ? (
        <section className="surface">
          <ReloadState onRetry={list.reload} label={T.loadError} />
        </section>
      ) : !fresh ? (
        <LoadingState />
      ) : rows.length === 0 ? (
        <AdminEmpty icon={view === "pending" ? IconSuccess : IconStatus} title={view === "pending" ? T.emptyPending : T.emptyAll} />
      ) : (
        <ul className="grid grid-cols-1 gap-3 lg:grid-cols-2">
          {rows.map((r) => (
            <li key={r.id} className="surface flex flex-col gap-3 p-4">
              <div className="flex items-start gap-3">
                <span className="min-w-0 flex-1">
                  <span className="flex flex-wrap items-center gap-1.5">
                    <Badge variant={variantOf(r.status)}>{T.status[r.status]}</Badge>
                    {r.origin === "whatsapp" && <Badge variant="neutral">{T.whatsapp}</Badge>}
                  </span>
                  <span className="mt-1 block font-bold">{T.order.replace("{n}", String(r.number))}</span>
                  <span className="block truncate text-sm">{r.driver_name || r.driver_phone}</span>
                  {r.driver_phone && (
                    <a dir="ltr" className="inline-flex items-center gap-1 text-sm underline" href={`tel:${r.driver_phone}`}>
                      <IconPhone size={13} />
                      {r.driver_phone}
                    </a>
                  )}
                </span>
                <span className="shrink-0 text-end">
                  <span className="figure block">{T.since.replace("{t}", fmtSince(r.created_at))}</span>
                  <span className="block text-xs text-ink-muted" dir="ltr">
                    {fmtDateTime(r.created_at)}
                  </span>
                </span>
              </div>

              <p className="border-s-2 border-line ps-2 text-sm">
                <span className="block">{T.fee.replace("{fee}", fmtMoney(r.fee))}</span>
                {r.status === "pending" && (
                  <span className="block font-bold">{T.preview.replace("{fee}", fmtMoney(r.preview))}</span>
                )}
              </p>

              {r.status === "pending" ? (
                <>
                  {r.fee_manual && <Alert tone="warning">{T.manualWarn}</Alert>}
                  {canManage && (
                    <>
                      <Textarea
                        label={T.note}
                        placeholder={T.notePlaceholder}
                        rows={2}
                        value={notes[r.id] ?? ""}
                        disabled={busyId === r.id}
                        onChange={(e) => setNotes((n) => ({ ...n, [r.id]: e.target.value }))}
                      />
                      <div className="mt-auto grid grid-cols-1 gap-2 border-t border-line-soft pt-3 sm:grid-cols-2">
                        <Button
                          className="w-full"
                          disabled={!!busyId || r.fee_manual}
                          onClick={() => void decide(r, "approve")}
                        >
                          {T.approve}
                        </Button>
                        <Button
                          variant="danger"
                          className="w-full"
                          disabled={!!busyId}
                          onClick={() => void decide(r, "reject")}
                        >
                          {T.reject}
                        </Button>
                      </div>
                    </>
                  )}
                </>
              ) : (
                <div className="space-y-0.5 rounded-control bg-field px-3 py-2 text-sm">
                  {r.note && <p>{r.note}</p>}
                  {(r.decided_by || r.decided_at) && (
                    <p className="text-xs text-ink-muted">
                      {T.decidedBy
                        .replace("{name}", r.decided_by || "—")
                        .replace("{t}", r.decided_at ? fmtDateTime(r.decided_at) : "")}
                    </p>
                  )}
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </PageContainer>
  );
}
