import { memo, useCallback, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { RefreshCw, X } from "lucide-react";
import { PageHeader } from "@/shared/components/page-header";
import {
  ListPage,
  ListPanel,
  ListPanelPlaceholder,
  TABLE_HEAD_CLASS,
  TABLE_ROW_CLASS,
} from "@/shared/components/list-panel";
import { cn } from "@/shared/lib/utils";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAppStore } from "@/shared/hooks/use-app-state";
import { getApi } from "@/shared/lib/api";
import { formatBytes } from "@/shared/lib/utils";
import { useI18n } from "@/shared/i18n";
import type {
  ConnectionItem,
  ConnectionsSnapshot,
} from "@/entities/mihomo/types";

function sameConnection(a: ConnectionItem, b: ConnectionItem): boolean {
  return (
    a.upload === b.upload &&
    a.download === b.download &&
    a.start === b.start &&
    a.rule === b.rule &&
    a.rulePayload === b.rulePayload &&
    a.metadata.host === b.metadata.host &&
    a.metadata.destinationIP === b.metadata.destinationIP &&
    a.metadata.destinationPort === b.metadata.destinationPort &&
    a.metadata.process === b.metadata.process &&
    a.metadata.type === b.metadata.type &&
    (a.chains?.length ?? 0) === (b.chains?.length ?? 0) &&
    (a.chains ?? []).every((c, i) => c === b.chains?.[i])
  );
}

/** Merge snapshot connections, reusing unchanged row objects by id. */
function reuseConnections(
  prev: ConnectionsSnapshot | null,
  next: ConnectionsSnapshot,
): ConnectionsSnapshot {
  const prevById = new Map(prev?.connections?.map((c) => [c.id, c]) ?? []);
  const connections = next.connections.map((c) => {
    const old = prevById.get(c.id);
    return old && sameConnection(old, c) ? old : c;
  });
  return { ...next, connections };
}

const ConnectionRow = memo(function ConnectionRow({
  conn,
  onClose,
}: {
  conn: ConnectionItem;
  onClose: (id: string) => void;
}) {
  const host =
    conn.metadata.host ||
    `${conn.metadata.destinationIP ?? ""}:${conn.metadata.destinationPort ?? ""}`;
  const chain = useMemo(
    () => [...(conn.chains || [])].reverse().join(" → ") || "—",
    [conn.chains],
  );
  return (
    <div
      className={cn(
        TABLE_ROW_CLASS,
        "grid grid-cols-[1.2fr_0.8fr_0.8fr_0.6fr_0.5fr_28px] hover:bg-secondary/40",
      )}
    >
      <span className="truncate" title={host}>
        {host || "—"}
      </span>
      <span className="truncate text-muted-foreground">
        {conn.metadata.process || conn.metadata.type || "—"}
      </span>
      <span className="truncate text-muted-foreground">{chain}</span>
      <span className="truncate text-muted-foreground">
        {conn.rule}
        {conn.rulePayload ? `(${conn.rulePayload})` : ""}
      </span>
      <span className="text-right tabular-nums text-muted-foreground">
        {formatBytes(conn.download + conn.upload)}
      </span>
      <Button
        variant="ghost"
        size="icon"
        className="size-6 shrink-0 text-muted-foreground"
        onClick={() => onClose(conn.id)}
        aria-label="Close"
      >
        <X className="size-3.5" strokeWidth={1.8} />
      </Button>
    </div>
  );
});

export function ConnectionsPage() {
  const core = useAppStore((s) => s.core);
  const { t } = useI18n();
  const [data, setData] = useState<ConnectionsSnapshot | null>(null);
  const [query, setQuery] = useState("");
  const running = core?.status === "running";

  const load = useCallback(async () => {
    if (!running) {
      setData(null);
      return;
    }
    try {
      const next = await getApi().getConnections();
      setData((prev) => reuseConnections(prev, next));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    }
  }, [running]);

  useEffect(() => {
    void load();
    if (!running) return;
    const timer = setInterval(() => void load(), 2000);
    return () => clearInterval(timer);
  }, [load, running]);

  const rows = useMemo(() => {
    const list = data?.connections ?? [];
    const q = query.trim().toLowerCase();
    if (!q) return list;
    return list.filter((c) => {
      const host = c.metadata.host || c.metadata.destinationIP || "";
      const process = c.metadata.process || "";
      const chain = c.chains?.join(" ") || "";
      return (
        host.toLowerCase().includes(q) ||
        process.toLowerCase().includes(q) ||
        chain.toLowerCase().includes(q) ||
        c.rule.toLowerCase().includes(q)
      );
    });
  }, [data, query]);

  const handleClose = useCallback(
    (id: string) => void closeOne(id),
    // closeOne is stable per running state; load identity changes with it
    [running], // eslint-disable-line react-hooks/exhaustive-deps
  );

  async function closeOne(id: string) {
    try {
      await getApi().closeConnection(id);
      await load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    }
  }

  async function closeAll() {
    try {
      await getApi().closeAllConnections();
      await load();
      toast.success(t.connections.closedAll);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    }
  }

  if (!running) {
    return (
      <ListPage>
        <PageHeader
          title={t.connections.title}
          description={t.connections.desc}
        />
        <ListPanelPlaceholder>{t.connections.needCore}</ListPanelPlaceholder>
      </ListPage>
    );
  }

  return (
    <ListPage>
      <PageHeader
        title={t.connections.title}
        description={`${rows.length} ${t.connections.active} · ${t.connections.up} ${formatBytes(data?.uploadTotal ?? 0)} · ${t.connections.down} ${formatBytes(data?.downloadTotal ?? 0)}`}
        actions={
          <>
            <Button
              variant="secondary"
              size="sm"
              className="text-muted-foreground"
              onClick={() => void load()}
            >
              <RefreshCw className="size-3.5" strokeWidth={1.8} />
              {t.connections.refresh}
            </Button>
            <Button
              variant="destructive"
              size="sm"
              onClick={() => void closeAll()}
            >
              {t.connections.closeAll}
            </Button>
          </>
        }
      />

      <Input
        className="max-w-72 shrink-0"
        placeholder={t.connections.filter}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />

      <ListPanel
        isEmpty={!rows.length}
        empty={t.connections.empty}
        header={
          <div
            className={cn(
              TABLE_HEAD_CLASS,
              "grid grid-cols-[1.2fr_0.8fr_0.8fr_0.6fr_0.5fr_28px]",
            )}
          >
            <span>{t.connections.host}</span>
            <span>{t.connections.process}</span>
            <span>{t.connections.chain}</span>
            <span>{t.connections.rule}</span>
            <span className="text-right">{t.connections.traffic}</span>
            <span />
          </div>
        }
      >
        {rows.map((c) => (
          <ConnectionRow key={c.id} conn={c} onClose={handleClose} />
        ))}
      </ListPanel>
    </ListPage>
  );
}
