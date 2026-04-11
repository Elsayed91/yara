import { useEffect, useState } from 'react';
import { api } from '../../api/rest';
import type { ProjectProfile } from '../../api/rest';

function maskWebhook(url?: string): string {
  if (!url) return '';
  try { return new URL(url).host; } catch { return url.slice(0, 24); }
}

export function ConfigTab({
  projectDir,
  currentCost,
}: {
  projectDir?: string;
  currentCost?: number;
  currentTokensIn?: number;
  currentTokensOut?: number;
}) {
  const [profile, setProfile] = useState<ProjectProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!projectDir) { setLoading(false); setError('No project directory'); return; }
    setLoading(true);
    api.getProjectProfile(projectDir)
      .then(setProfile)
      .catch(() => setError('Could not load profile'))
      .finally(() => setLoading(false));
  }, [projectDir]);

  if (loading) {
    return (
      <div className="flex-1 animate-entrance-fade flex items-center justify-center min-h-[200px]">
        <div className="w-6 h-6 border-2 border-primary/30 border-t-primary rounded-full animate-spin" />
      </div>
    );
  }

  if (error || !profile) {
    return (
      <div className="flex-1 animate-entrance flex items-center justify-center min-h-[200px]">
        <div className="text-center">
          <p className="text-[0.6875rem] font-mono text-on-surface-variant/25 uppercase tracking-widest mb-2">
            {error ?? 'No profile'}
          </p>
          <code className="text-[0.6875rem] font-mono text-on-surface-variant/40 bg-surface-container-high/50 px-2 py-1 rounded-sm">
            yara --init
          </code>
        </div>
      </div>
    );
  }

  // Gather all data
  const engine = profile.engine || 'claude';
  const model = profile.model;
  const lang = profile.project?.language;
  const framework = profile.project?.framework;
  const projectName = profile.project?.name;
  const timeout = profile.idleTimeout;

  const limits = profile.costLimits;
  const hasLimits = limits && (limits.maxCostPerTask != null || limits.maxCostPerSession != null || limits.maxTokensIn != null || limits.maxTokensOut != null);

  const hooks = profile.hooks;
  const hookEntries = [
    { key: 'pre_loop', label: 'Pre-Loop', cmd: hooks?.pre_loop },
    { key: 'pre_task', label: 'Pre-Task', cmd: hooks?.pre_task },
    { key: 'post_task', label: 'Post-Task', cmd: hooks?.post_task },
    { key: 'on_merge', label: 'On Merge', cmd: hooks?.on_merge },
    { key: 'post_loop', label: 'Post-Loop', cmd: hooks?.post_loop },
    { key: 'on_failure', label: 'On Failure', cmd: hooks?.on_failure },
  ];
  const activeHooks = hookEntries.filter(h => h.cmd);

  const integrations = [
    { name: 'Discord', url: profile.notifications?.discord_webhook },
    { name: 'Slack', url: profile.notifications?.slack_webhook },
    { name: 'Webhook', url: profile.notifications?.custom_webhook },
  ];
  const hitl = profile.hitl;
  const rules = profile.rules ?? [];
  const boundaries = profile.boundaries ?? [];

  // Budget usage
  const budgetPct = (hasLimits && limits!.maxCostPerSession != null && currentCost != null && currentCost > 0)
    ? Math.min((currentCost / limits!.maxCostPerSession) * 100, 100)
    : null;

  return (
    <div className="flex-1 animate-entrance">

      {/* ── Identity strip: engine + metadata in one tight row ─── */}
      <div className="flex items-baseline gap-3 flex-wrap pb-5 border-b border-outline-variant/10">
        <span className="text-2xl font-light text-on-surface">{engine}</span>
        {model && <span className="text-sm font-mono text-on-surface-variant/40">{model}</span>}
        <span className="text-on-surface-variant/10">·</span>
        {[projectName, lang, framework].filter(Boolean).map((v, i) => (
          <span key={i} className="text-[0.6875rem] font-mono text-on-surface-variant/30">{v}</span>
        ))}
        {timeout && <span className="text-[0.6875rem] font-mono text-on-surface-variant/20">{timeout}s timeout</span>}
      </div>

      {/* ── Dense 4-column grid: Limits | Connections | Hooks | HITL ── */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-6 mt-5">

        {/* Limits */}
        <div>
          <SectionHead label="Limits" />
          {hasLimits ? (
            <div className="space-y-1.5">
              {limits!.maxCostPerSession != null && <KV k="Session" v={`$${limits!.maxCostPerSession}`} />}
              {limits!.maxCostPerTask != null && <KV k="Per task" v={`$${limits!.maxCostPerTask}`} />}
              {limits!.maxTokensIn != null && <KV k="Tokens in" v={fmtNum(limits!.maxTokensIn)} />}
              {limits!.maxTokensOut != null && <KV k="Tokens out" v={fmtNum(limits!.maxTokensOut)} />}
              {limits!.onLimit && <KV k="Action" v={limits!.onLimit} />}
              {budgetPct != null && (
                <div className="pt-1.5">
                  <div className="h-1 bg-surface-container-high rounded-full overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all ${budgetPct >= 90 ? 'bg-warning' : 'bg-primary/40'}`}
                      style={{ width: `${budgetPct}%` }}
                    />
                  </div>
                  <span className={`text-[0.5rem] font-mono tabular-nums ${budgetPct >= 90 ? 'text-warning/70' : 'text-on-surface-variant/20'}`}>
                    {budgetPct.toFixed(0)}% used
                  </span>
                </div>
              )}
            </div>
          ) : (
            <Dim>No limits</Dim>
          )}
        </div>

        {/* Connections */}
        <div>
          <SectionHead label="Connections" />
          <div className="space-y-1.5">
            {integrations.map(({ name, url }) => (
              <div key={name} className="flex items-center gap-2 text-[0.6875rem] font-mono">
                <span className={`w-1.5 h-1.5 rounded-full ${url ? 'bg-success' : 'bg-outline-variant/15'}`} />
                <span className={url ? 'text-on-surface-variant/50' : 'text-on-surface-variant/20'}>{name}</span>
                {url && (
                  <span className="text-on-surface-variant/20 truncate ml-auto text-[0.5625rem]">{maskWebhook(url)}</span>
                )}
              </div>
            ))}
          </div>
        </div>

        {/* Hooks */}
        <div>
          <SectionHead label="Hooks" right={activeHooks.length > 0 ? `${activeHooks.length}/6` : undefined} />
          {activeHooks.length > 0 ? (
            <div className="space-y-1.5">
              {hookEntries.map(({ key, label, cmd }) => (
                <div key={key} className="flex items-center gap-2 text-[0.6875rem] font-mono">
                  <span className={`w-1.5 h-1.5 rounded-full ${cmd ? 'bg-primary/50' : 'bg-outline-variant/15'}`} />
                  <span className={cmd ? 'text-on-surface-variant/50' : 'text-on-surface-variant/20'}>{label}</span>
                </div>
              ))}
              {/* Show active hook commands */}
              <div className="pt-1.5 border-t border-outline-variant/5 space-y-1 mt-1.5">
                {activeHooks.map(({ key, label, cmd }) => (
                  <div key={key} title={cmd!}>
                    <span className="text-[0.5rem] font-mono text-on-surface-variant/20 uppercase tracking-wider">{label}</span>
                    <div className="text-[0.5625rem] font-mono text-on-surface-variant/30 truncate">{cmd}</div>
                  </div>
                ))}
              </div>
            </div>
          ) : (
            <Dim>No hooks</Dim>
          )}
        </div>

        {/* HITL */}
        <div>
          <SectionHead label="HITL" />
          {hitl ? (
            <div className="space-y-1.5 text-[0.6875rem] font-mono">
              <div className="flex items-center gap-2">
                <span className={`w-1.5 h-1.5 rounded-full ${hitl.enabled ? 'bg-success' : 'bg-outline-variant/15'}`} />
                <span className={hitl.enabled ? 'text-on-surface-variant/50' : 'text-on-surface-variant/20'}>
                  {hitl.enabled ? 'Enabled' : 'Disabled'}
                </span>
              </div>
              {hitl.enabled && (
                <>
                  {hitl.default_timeout > 0 && <KV k="Timeout" v={`${hitl.default_timeout}s`} />}
                  {hitl.checkin_interval > 0 && <KV k="Check-in" v={`${hitl.checkin_interval}m`} />}
                  <KV k="Agent Q" v={hitl.agent_questions ? 'Yes' : 'No'} />
                  {(hitl.approval_gates?.length ?? 0) > 0 && (
                    <div className="pt-1.5 border-t border-outline-variant/5">
                      {hitl.approval_gates!.map((g, i) => (
                        <div key={i} className="text-[0.5625rem] text-on-surface-variant/30">
                          {g.name} <span className="text-on-surface-variant/15">→</span> {g.trigger}
                        </div>
                      ))}
                    </div>
                  )}
                  {(hitl.escalation_chain?.length ?? 0) > 0 && (
                    <div className="pt-1.5 border-t border-outline-variant/5">
                      {hitl.escalation_chain!.map((s, i) => (
                        <div key={i} className="text-[0.5625rem] text-on-surface-variant/30">
                          {s.channel} <span className="text-on-surface-variant/15">@</span> {s.delay_minutes}m
                        </div>
                      ))}
                    </div>
                  )}
                </>
              )}
            </div>
          ) : (
            <Dim>Not configured</Dim>
          )}
        </div>
      </div>

      {/* ── Rules & Boundaries: dense, side-by-side ──────────────── */}
      {(rules.length > 0 || boundaries.length > 0) && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 mt-6 pt-5 border-t border-outline-variant/10">
          {rules.length > 0 && (
            <div>
              <SectionHead label="Rules" right={`${rules.length}`} />
              <div className="space-y-1 pl-3 border-l border-primary/15">
                {rules.map((rule, i) => (
                  <div key={i} className="text-[0.6875rem] text-on-surface-variant/45 leading-relaxed" title={rule}>
                    {rule.length > 100 ? rule.slice(0, 97) + '...' : rule}
                  </div>
                ))}
              </div>
            </div>
          )}
          {boundaries.length > 0 && (
            <div>
              <SectionHead label="Boundaries" right={`${boundaries.length}`} />
              <div className="space-y-1 pl-3 border-l border-error/15">
                {boundaries.map((b, i) => (
                  <div key={i} className="text-[0.6875rem] text-on-surface-variant/45 leading-relaxed" title={b}>
                    {b.length > 100 ? b.slice(0, 97) + '...' : b}
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {/* ── Description if present ───────────────────────────────── */}
      {profile.project?.description && (
        <div className="mt-5 pt-4 border-t border-outline-variant/5">
          <p className="text-[0.75rem] text-on-surface-variant/35 leading-relaxed max-w-2xl">{profile.project.description}</p>
        </div>
      )}
    </div>
  );
}

/* ── Primitives ──────────────────────────────────────────────── */

function SectionHead({ label, right }: { label: string; right?: string }) {
  return (
    <div className="flex items-baseline justify-between mb-3">
      <span className="text-[0.5625rem] font-mono text-on-surface-variant/30 uppercase tracking-[0.15em]">{label}</span>
      {right && <span className="text-[0.5625rem] font-mono text-on-surface-variant/15 tabular-nums">{right}</span>}
    </div>
  );
}

function KV({ k, v }: { k: string; v: string }) {
  return (
    <div className="flex items-baseline justify-between text-[0.6875rem] font-mono">
      <span className="text-on-surface-variant/25">{k}</span>
      <span className="text-on-surface/70 tabular-nums">{v}</span>
    </div>
  );
}

function Dim({ children }: { children: string }) {
  return <span className="text-[0.6875rem] font-mono text-on-surface-variant/15">{children}</span>;
}

function fmtNum(v: number): string {
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}M`;
  if (v >= 1000) return `${(v / 1000).toFixed(0)}k`;
  return String(v);
}
