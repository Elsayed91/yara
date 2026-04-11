import { useEffect, useState } from 'react';
import { api } from '../../api/rest';
import type { ProjectProfile } from '../../api/rest';

function Row({ label, value, mono = true }: { label: string; value?: string | number | null; mono?: boolean }) {
  if (value == null || value === '') return null;
  return (
    <div className="flex justify-between items-start gap-3 text-xs">
      <span className="text-on-surface-variant/40 font-mono shrink-0">{label}</span>
      <span className={`text-on-surface text-right truncate max-w-[220px] ${mono ? 'font-mono tabular-nums' : ''}`} title={String(value)}>{value}</span>
    </div>
  );
}

function TagList({ items }: { items: string[] }) {
  if (items.length === 0) return <span className="text-xs font-mono text-on-surface-variant/20">None configured</span>;
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((item, i) => (
        <span
          key={i}
          className="inline-block px-2 py-0.5 text-[0.6875rem] font-mono text-on-surface-variant/50 bg-surface-container-high/50 border border-outline-variant/10 rounded-sm"
          title={item}
        >
          {item.length > 60 ? item.slice(0, 57) + '...' : item}
        </span>
      ))}
    </div>
  );
}

function maskWebhook(url?: string): string {
  if (!url) return '';
  try {
    const u = new URL(url);
    const path = u.pathname;
    return `${u.host}${path.length > 20 ? path.slice(0, 17) + '...' : path}`;
  } catch {
    return url.length > 30 ? url.slice(0, 27) + '...' : url;
  }
}

function BudgetGauge({ label, current, limit }: { label: string; current: number; limit: number }) {
  const fraction = limit > 0 ? Math.min(current / limit, 1) : 0;
  const pct = Math.round(fraction * 100);
  const isOver = fraction >= 0.9;
  return (
    <div className="mt-3">
      <div className="flex justify-between text-[0.6875rem] font-mono mb-1">
        <span className="text-on-surface-variant/40">{label}</span>
        <span className={`tabular-nums ${isOver ? 'text-warning' : 'text-on-surface-variant/40'}`}>{pct}%</span>
      </div>
      <div className="h-1.5 bg-surface-container-high rounded-full overflow-hidden">
        <div
          className={`h-full rounded-full transition-all duration-500 ${isOver ? 'bg-warning' : 'bg-primary/50'}`}
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

function StatusDot({ active }: { active: boolean }) {
  return <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${active ? 'bg-success' : 'bg-outline-variant/20'}`} />;
}

export function ConfigTab({
  projectDir,
  currentCost,
  currentTokensIn,
  currentTokensOut,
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
    if (!projectDir) {
      setLoading(false);
      setError('No project directory');
      return;
    }
    setLoading(true);
    setError(null);
    api.getProjectProfile(projectDir)
      .then(setProfile)
      .catch(() => setError('Could not load profile'))
      .finally(() => setLoading(false));
  }, [projectDir]);

  if (loading) {
    return (
      <div className="flex-1 animate-entrance-fade">
        <div className="flex flex-col items-center justify-center min-h-[200px]">
          <div className="skeleton h-5 w-32 mb-4" />
          <div className="skeleton h-3 w-48" />
        </div>
      </div>
    );
  }

  if (error || !profile) {
    return (
      <div className="flex-1 animate-entrance">
        <div className="flex flex-col items-center justify-center min-h-[200px]">
          <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 uppercase tracking-widest">
            {error ?? 'No profile available'}
          </span>
          <p className="text-[0.6875rem] font-mono text-on-surface-variant/20 mt-2">
            Run <code className="bg-surface-container-high px-1.5 py-0.5 rounded-sm">yara --init</code> to create a project profile
          </p>
        </div>
      </div>
    );
  }

  const hasCostLimits = profile.costLimits && (
    profile.costLimits.maxCostPerTask != null ||
    profile.costLimits.maxCostPerSession != null ||
    profile.costLimits.maxTokensIn != null ||
    profile.costLimits.maxTokensOut != null
  );
  const hasHooks = profile.hooks && Object.values(profile.hooks).some(Boolean);

  return (
    <div className="flex-1 animate-entrance space-y-6">
      {/* ── Engine identity ────────────────────────────────────────── */}
      <div className="border-b border-outline-variant/10 pb-5">
        <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-2">Engine</div>
        <div className="flex items-baseline gap-2 flex-wrap">
          <span className="text-lg font-light text-on-surface">{profile.engine || 'default'}</span>
          {profile.model && (
            <span className="text-xs font-mono text-on-surface-variant/40">· {profile.model}</span>
          )}
          {profile.idleTimeout && (
            <span className="text-[0.6875rem] font-mono text-on-surface-variant/25">· {profile.idleTimeout}s timeout</span>
          )}
        </div>
        {(profile.project?.name || profile.project?.language || profile.project?.framework) && (
          <div className="flex items-center gap-2 mt-1.5 text-xs font-mono text-on-surface-variant/30">
            {profile.project?.name && <span>{profile.project.name}</span>}
            {profile.project?.language && <span>· {profile.project.language}</span>}
            {profile.project?.framework && <span>· {profile.project.framework}</span>}
          </div>
        )}
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-8">
        {/* ── Left column ──────────────────────────────────────────── */}
        <div className="space-y-6">
          {/* Cost Limits */}
          <div>
            <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Cost Limits</div>
            {hasCostLimits ? (
              <div>
                <div className="space-y-2">
                  {profile.costLimits!.maxCostPerSession != null && (
                    <Row label="Max / Session" value={`$${profile.costLimits!.maxCostPerSession}`} />
                  )}
                  {profile.costLimits!.maxCostPerTask != null && (
                    <Row label="Max / Task" value={`$${profile.costLimits!.maxCostPerTask}`} />
                  )}
                  {profile.costLimits!.maxTokensIn != null && (
                    <Row label="Max Tokens In" value={profile.costLimits!.maxTokensIn.toLocaleString()} />
                  )}
                  {profile.costLimits!.maxTokensOut != null && (
                    <Row label="Max Tokens Out" value={profile.costLimits!.maxTokensOut.toLocaleString()} />
                  )}
                  {profile.costLimits!.onLimit && (
                    <Row label="On Limit" value={profile.costLimits!.onLimit} />
                  )}
                </div>
                {profile.costLimits!.maxCostPerSession != null && currentCost != null && currentCost > 0 && (
                  <BudgetGauge label="Session Budget" current={currentCost} limit={profile.costLimits!.maxCostPerSession} />
                )}
                {profile.costLimits!.maxTokensIn != null && currentTokensIn != null && currentTokensIn > 0 && (
                  <BudgetGauge label="Input Token Budget" current={currentTokensIn} limit={profile.costLimits!.maxTokensIn} />
                )}
                {profile.costLimits!.maxTokensOut != null && currentTokensOut != null && currentTokensOut > 0 && (
                  <BudgetGauge label="Output Token Budget" current={currentTokensOut} limit={profile.costLimits!.maxTokensOut} />
                )}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/20">No limits configured</span>
            )}
          </div>

          {/* Rules */}
          {(profile.rules?.length ?? 0) > 0 && (
            <div>
              <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">
                Rules
                <span className="text-on-surface-variant/20 ml-1.5 normal-case tracking-normal">{profile.rules.length}</span>
              </div>
              <TagList items={profile.rules} />
            </div>
          )}

          {/* Boundaries */}
          {(profile.boundaries?.length ?? 0) > 0 && (
            <div>
              <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">
                Boundaries
                <span className="text-on-surface-variant/20 ml-1.5 normal-case tracking-normal">{profile.boundaries.length}</span>
              </div>
              <TagList items={profile.boundaries} />
            </div>
          )}

          {/* Description */}
          {profile.project?.description && (
            <div>
              <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Description</div>
              <p className="text-xs text-on-surface-variant/50 leading-relaxed">{profile.project.description}</p>
            </div>
          )}
        </div>

        {/* ── Right column ─────────────────────────────────────────── */}
        <div className="space-y-6">
          {/* Integrations */}
          <div>
            <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Integrations</div>
            <div className="space-y-2">
              {([
                { label: 'Discord', url: profile.notifications?.discord_webhook },
                { label: 'Slack', url: profile.notifications?.slack_webhook },
                { label: 'Custom', url: profile.notifications?.custom_webhook },
              ] as const).map(({ label, url }) => (
                <div key={label} className="flex items-center gap-2 text-xs font-mono">
                  <StatusDot active={!!url} />
                  <span className="text-on-surface-variant/40 w-14 shrink-0">{label}</span>
                  <span className="text-on-surface-variant/25 truncate">{url ? maskWebhook(url) : '—'}</span>
                </div>
              ))}
            </div>
          </div>

          {/* Human-in-the-Loop */}
          <div>
            <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Human-in-the-Loop</div>
            {profile.hitl ? (
              <div className="space-y-2">
                <div className="flex items-center gap-2 text-xs font-mono">
                  <StatusDot active={profile.hitl.enabled} />
                  <span className="text-on-surface-variant/50">{profile.hitl.enabled ? 'Enabled' : 'Disabled'}</span>
                </div>
                {profile.hitl.enabled && (
                  <div className="space-y-1.5 pl-3.5">
                    {profile.hitl.default_timeout > 0 && <Row label="Timeout" value={`${profile.hitl.default_timeout}s`} />}
                    {profile.hitl.checkin_interval > 0 && <Row label="Check-in" value={`${profile.hitl.checkin_interval}m`} />}
                    <Row label="Agent Questions" value={profile.hitl.agent_questions ? 'Yes' : 'No'} />
                    {(profile.hitl.approval_gates?.length ?? 0) > 0 && (
                      <div className="mt-2">
                        <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 block mb-1.5">Approval Gates</span>
                        <div className="space-y-1">
                          {profile.hitl.approval_gates!.map((gate, i) => (
                            <div key={i} className="text-[0.6875rem] font-mono text-on-surface-variant/40">
                              {gate.name} <span className="text-on-surface-variant/20">on</span> {gate.trigger}
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                    {(profile.hitl.escalation_chain?.length ?? 0) > 0 && (
                      <div className="mt-2">
                        <span className="text-[0.6875rem] font-mono text-on-surface-variant/25 block mb-1.5">Escalation</span>
                        <div className="space-y-1">
                          {profile.hitl.escalation_chain!.map((step, i) => (
                            <div key={i} className="text-[0.6875rem] font-mono text-on-surface-variant/40">
                              {step.channel} <span className="text-on-surface-variant/20">after</span> {step.delay_minutes}m
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                )}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/20">Not configured</span>
            )}
          </div>

          {/* Hooks */}
          <div>
            <div className="text-[0.6875rem] font-mono text-on-surface-variant/30 uppercase tracking-widest mb-3">Hooks</div>
            {hasHooks ? (
              <div className="space-y-1.5">
                {([
                  { label: 'Pre-Loop', value: profile.hooks!.pre_loop },
                  { label: 'Pre-Task', value: profile.hooks!.pre_task },
                  { label: 'Post-Task', value: profile.hooks!.post_task },
                  { label: 'On Merge', value: profile.hooks!.on_merge },
                  { label: 'Post-Loop', value: profile.hooks!.post_loop },
                  { label: 'On Failure', value: profile.hooks!.on_failure },
                ] as const).map(({ label, value }) => {
                  if (!value) return null;
                  return (
                    <div key={label} className="flex items-center gap-2 text-xs font-mono">
                      <StatusDot active />
                      <span className="text-on-surface-variant/40 w-20 shrink-0">{label}</span>
                      <span className="text-on-surface-variant/50 truncate">{value}</span>
                    </div>
                  );
                })}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/20">No hooks configured</span>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
