import { formatTokens } from '../../utils/format';

interface MetricsPanelProps {
  inputTokens: number;
  outputTokens: number;
  estimatedCost: string;
}

export function MetricsPanel({ inputTokens, outputTokens, estimatedCost }: MetricsPanelProps) {
  const total = inputTokens + outputTokens;

  return (
    <div className="p-5 ghost-border bg-surface-container-lowest rounded-lg">
      <h3 className="text-[0.6875rem] font-bold text-on-surface-variant uppercase tracking-widest mb-4">
        Real-time Metrics
      </h3>
      <div className="grid grid-cols-2 gap-4">
        <div>
          <p className="text-[10px] text-on-surface-variant uppercase mb-1" id="tokens-label">Tokens Used</p>
          <p className="text-xl font-mono font-medium text-on-surface" aria-labelledby="tokens-label" title={`${total.toLocaleString()} tokens`}>
            {formatTokens(total)}
          </p>
        </div>
        <div>
          <p className="text-[10px] text-on-surface-variant uppercase mb-1" id="cost-label">Est. Cost</p>
          <p className="text-xl font-mono font-medium text-on-surface" aria-labelledby="cost-label">
            {estimatedCost || '$0.00'}
          </p>
        </div>
        <div className="col-span-2 pt-2 border-t border-outline-variant/10">
          <p className="text-[10px] text-on-surface-variant uppercase mb-1">Input / Output</p>
          <div className="flex items-center gap-2">
            <p className="text-sm font-mono text-on-surface-variant">
              <span className="text-primary">{formatTokens(inputTokens)}</span>
              <span className="mx-1 opacity-30">/</span>
              <span>{formatTokens(outputTokens)}</span>
            </p>
            <div
              className="flex-1 h-1 bg-surface-variant rounded-sm overflow-hidden"
              role="progressbar"
              aria-label="Input to output token ratio"
              aria-valuenow={total > 0 ? Math.round((inputTokens / total) * 100) : 0}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div
                className="h-full gradient-progress transition-all duration-500"
                style={{ width: total > 0 ? `${Math.min((inputTokens / total) * 100, 100)}%` : '0%' }}
              />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
