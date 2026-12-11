import { createFileRoute, Link } from "@tanstack/react-router";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/utils";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Text } from "@/components/ui/text";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Puzzle, Copy, Check, AlertTriangle, Router, KeyRound, Activity, Download, LogOut } from "lucide-react";
import { ErrorBoundary } from "@/components/error-boundary";
import { IntegrationsCard } from "@/components/settings/integrations-card";
import { TeamCard } from "@/components/settings/team-card";
import { ApiMcpCard } from "@/components/settings/api-mcp-card"; // mcp
import { BillingCard } from "@/components/settings/billing-card"; // billing
import { DraftsCard } from "@/components/settings/drafts-card";
import { ProductTypeCard } from "@/components/settings/product-type-card";
import { BILLING_QUERY, getBilling } from "@/lib/billing-api";
import {
  getExtensionToken,
  rotateExtensionToken,
  revokeExtensionToken,
  getLLMConfig,
  getLLMUsage,
  saveLLMConfig,
  saveLLMProviderKey,
  verifyLLMProvider,
  deleteLLMProviderKey,
  getExtensionDownloadStatus,
  type LLMConfigResponse,
  type LLMModelTarget,
  type LLMProviderStatus,
} from "@/lib/api";

const TABS = [
  { key: "account", label: "Account" },
  { key: "team", label: "Team" },
  { key: "billing", label: "Plan & billing" },
  { key: "replies", label: "Replies" },
  { key: "product", label: "Product" },
  { key: "integrations", label: "Integrations" },
  { key: "ai", label: "AI providers" }, // self-hosted only
] as const;
type TabKey = (typeof TABS)[number]["key"];
const isTab = (v: unknown): v is TabKey => TABS.some((t) => t.key === v);

export const Route = createFileRoute("/_dashboard/settings")({
  validateSearch: (search: Record<string, unknown>): { tab?: TabKey } => ({
    tab: isTab(search.tab) ? search.tab : undefined,
  }),
  component: SettingsPage,
});


const modelSlots = [
  { key: "cheap", label: "Cheap", description: "Filtering, classification, and reply pre-checks" },
  { key: "strong", label: "Strong", description: "Reply drafting and product analysis" },
  { key: "embedding", label: "Embedding", description: "Mention and profile semantic matching" },
];

const routeRows = [
  ["filter", "Spam filter"],
  ["classify", "Intent classification"],
  ["pre_filter_reply", "Reply pre-filter"],
  ["draft_reply", "Reply drafting"],
  ["analyze_product", "Product analysis"],
  ["embed_mentions", "Mention embeddings"],
  ["embed_profiles", "Profile embeddings"],
  ["embed_documents", "Document embeddings"],
];

const CUSTOM_MODEL = "__custom";

function cloneModels(config?: LLMConfigResponse): Record<string, LLMModelTarget> {
  return {
    cheap: { provider: config?.models?.cheap?.provider ?? "", model: config?.models?.cheap?.model ?? "" },
    strong: { provider: config?.models?.strong?.provider ?? "", model: config?.models?.strong?.model ?? "" },
    embedding: { provider: config?.models?.embedding?.provider ?? "voyage", model: config?.models?.embedding?.model ?? "voyage-4-large" },
  };
}

function LLMRouterCard() {
  const queryClient = useQueryClient();
  const [keyDrafts, setKeyDrafts] = useState<Record<string, string>>({});
  // Two-step confirm for key removal: holds the provider awaiting confirmation.
  const [confirmRemove, setConfirmRemove] = useState<string | null>(null);
  const [models, setModels] = useState<Record<string, LLMModelTarget>>({});
  const [renderError, setRenderError] = useState<string | null>(null);
  const [routing, setRouting] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<string | null>(null);

  const { data: config, isLoading } = useQuery({
    queryKey: ["llm-config"],
    queryFn: getLLMConfig,
  });
  const { data: usage } = useQuery({
    queryKey: ["llm-usage"],
    queryFn: getLLMUsage,
  });

  useEffect(() => {
    if (!config) return;
    setModels(cloneModels(config));
    setRouting(config.routing ?? {});
  }, [config]);

  const saveKey = useMutation({
    mutationFn: async ({ provider, apiKey }: { provider: string; apiKey: string }) => {
      await saveLLMProviderKey(provider, apiKey);
      // Auto-verify immediately after saving so the user sees auth errors right away.
      await verifyLLMProvider(provider);
      return provider;
    },
    onSuccess: (provider) => {
      setKeyDrafts((prev) => ({ ...prev, [provider]: "" }));
      setMessage(`${provider} key saved and verified`);
      queryClient.invalidateQueries({ queryKey: ["llm-config"] });
    },
    onError: (err) => {
      const msg = err instanceof Error ? err.message : "Failed to save key";
      // The save itself may have succeeded but verification failed — refresh config
      // so the UI reflects the saved (but invalid) key, and surface the verify error.
      queryClient.invalidateQueries({ queryKey: ["llm-config"] });
      if (/verification failed|401|auth|unauthor|invalid key/i.test(msg)) {
        setMessage(`Key saved but verification failed: ${msg}. The key may be invalid or expired.`);
      } else {
        setMessage(msg);
      }
    },
  });

  const verify = useMutation({
    mutationFn: (provider: string) => verifyLLMProvider(provider),
    onSuccess: (_, provider) => setMessage(`${provider} verified`),
    onError: (err) => setMessage(err instanceof Error ? err.message : "Verification failed"),
  });

  // The DELETE endpoint and API client both existed; only this binding was
  // missing, so a saved key could be overwritten but never actually removed.
  const removeKey = useMutation({
    mutationFn: (provider: string) => deleteLLMProviderKey(provider),
    onSuccess: (_, provider) => {
      setKeyDrafts((prev) => ({ ...prev, [provider]: "" }));
      setMessage(`${provider} key removed`);
      queryClient.invalidateQueries({ queryKey: ["llm-config"] });
    },
    onError: (err) => setMessage(err instanceof Error ? err.message : "Failed to remove key"),
  });

  const saveRoutes = useMutation({
    mutationFn: () => saveLLMConfig({ models, routing }),
    onSuccess: () => {
      setMessage("AI Router config saved");
      queryClient.invalidateQueries({ queryKey: ["llm-config"] });
    },
    onError: (err) => setMessage(err instanceof Error ? err.message : "Failed to save routing"),
  });

  const providers: LLMProviderStatus[] = config?.providers ?? [];
  const providerByID = new Map(providers.map((provider) => [provider.provider, provider]));
  const chatProviders = providers.filter((p) => p.capabilities.includes("chat"));
  const embeddingProviders = providers.filter((p) => p.capabilities.includes("embedding"));
  const defaultModelFor = (provider: string) => providerByID.get(provider)?.default_model ?? "";
  const isKnownProvider = (provider: string) => providerByID.has(provider);

  function updateModel(slot: string, patch: Partial<LLMModelTarget>) {
    setModels((prev) => {
      const current = prev[slot] ?? { provider: "", model: "" };
      const next = { ...current, ...patch };
      if (patch.provider && !next.model) {
        next.model = defaultModelFor(patch.provider);
      }
      // Guard against selecting a provider/model that disappeared from config.
      if (next.provider && !isKnownProvider(next.provider)) {
        next.provider = "";
        next.model = "";
      }
      return { ...prev, [slot]: next };
    });
  }

  // Defensive wrapper: if model state ever drifts out of sync with the
  // provider list, reset it from the latest config instead of crashing.
  useEffect(() => {
    if (!config) return;
    setModels((prev) => {
      const next = { ...prev };
      for (const slot of modelSlots.map((s) => s.key)) {
        const slotModel = next[slot];
        if (slotModel?.provider && !isKnownProvider(slotModel.provider)) {
          next[slot] = { provider: "", model: "" };
        }
      }
      return next;
    });
  }, [config]);

  // Surface any unexpected render-time problem instead of letting it white-screen.
  if (renderError) {
    return (
      <Card>
        <CardContent className="p-6 space-y-4">
          <div className="flex items-center gap-2 text-destructive">
            <AlertTriangle className="h-5 w-5" />
            <Text as="p" className="font-medium">AI Router failed to load</Text>
          </div>
          <Text as="p" className="text-sm text-muted-foreground">{renderError}</Text>
          <button
            onClick={() => setRenderError(null)}
            className="px-4 py-2 text-sm font-medium rounded-lg border border-border bg-background hover:bg-accent"
          >
            Try again
          </button>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="size-9 shrink-0 rounded-lg border border-border bg-secondary flex items-center justify-center">
            <Router className="h-4 w-4 text-foreground-soft" />
          </div>
          <div>
            <CardTitle>AI Router</CardTitle>
            <CardDescription>
              Connect BYOK providers, choose cheap/strong/embedding models, and verify usage.
            </CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        <div className="flex flex-wrap items-center gap-2 p-3 rounded-lg border border-border bg-background">
          <Badge variant={config?.health.ready ? "outline" : "default"} size="sm">
            {isLoading ? "Loading" : config?.health.ready ? "Ready" : "Needs setup"}
          </Badge>
          <Text as="p" className="text-sm text-muted-foreground">
            Chat {config?.health.chat_ok ? "OK" : "missing"} · Strong {config?.health.strong_ok ? "OK" : "missing"} · Embedding {config?.health.embed_ok ? "OK" : "missing"}
          </Text>
          {message && <Text as="p" className="text-sm text-muted-foreground">{message}</Text>}
        </div>

        <div className="space-y-3">
          <div className="flex items-center gap-2">
            <KeyRound className="h-4 w-4" />
            <Text as="p" className="font-medium">Providers</Text>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            {providers.map((provider) => {
              const providerKey = provider.provider;
              return (
                <div key={providerKey} className="rounded-lg border border-border bg-background p-3 space-y-3">
                  <div className="flex items-center justify-between gap-2">
                    <div>
                      <Text as="p" className="font-medium">{provider.display_name}</Text>
                      <Text as="p" className="text-xs text-muted-foreground">
                        {provider.is_set ? `${provider.masked_key} · ${provider.key_source}` : provider.capabilities.join(", ")}
                      </Text>
                    </div>
                    <Badge variant={provider.is_set ? "outline" : "default"} size="sm">
                      {provider.is_set ? "Configured" : "No key"}
                    </Badge>
                  </div>
                  {/* wrap + a min-width on the input so the extra Remove action
                      cannot push the row past the card edge on narrow columns */}
                  <div className="flex flex-wrap gap-2">
                    <input
                      type="password"
                      placeholder={`Paste ${providerKey} key`}
                      value={keyDrafts[providerKey] ?? ""}
                      onChange={(e) => setKeyDrafts((prev) => ({ ...prev, [providerKey]: e.target.value }))}
                      className="flex-1 min-w-[8rem] px-2 py-1.5 text-sm rounded-lg border border-border bg-background text-foreground"
                    />
                    <button
                      onClick={() => saveKey.mutate({ provider: providerKey, apiKey: keyDrafts[providerKey] ?? "" })}
                      disabled={!keyDrafts[providerKey] || saveKey.isPending}
                      className="px-3 py-1.5 text-sm font-medium rounded-lg border border-border bg-background hover:bg-accent disabled:opacity-50"
                    >
                      Save
                    </button>
                    <button
                      onClick={() => verify.mutate(providerKey)}
                      disabled={!provider.is_set || verify.isPending}
                      className="px-3 py-1.5 text-sm font-medium rounded-lg border border-border bg-background hover:bg-accent disabled:opacity-50"
                    >
                      Verify
                    </button>
                    {provider.is_set && (
                      <button
                        onClick={() => {
                          if (confirmRemove === providerKey) {
                            removeKey.mutate(providerKey);
                            setConfirmRemove(null);
                          } else {
                            setConfirmRemove(providerKey);
                          }
                        }}
                        onBlur={() => setConfirmRemove((cur) => (cur === providerKey ? null : cur))}
                        disabled={removeKey.isPending}
                        title={`Remove the stored ${provider.display_name} key`}
                        className={`px-3 py-1.5 text-sm font-medium rounded-lg border disabled:opacity-50 ${
                          confirmRemove === providerKey
                            ? "border-destructive text-destructive bg-destructive/10"
                            : "border-border bg-background hover:bg-accent text-muted-foreground"
                        }`}
                      >
                        {confirmRemove === providerKey ? "Confirm?" : "Remove"}
                      </button>
                    )}
                  </div>
                  {provider.is_set && provider.key_source === "env" && (
                    <Text as="p" className="text-xs text-muted-foreground">
                      This key comes from a server environment variable, not this workspace.
                      Removing it here will not unset it — clear it from the server's .env.
                    </Text>
                  )}
                </div>
              );
            })}
          </div>
        </div>

        <div className="space-y-3">
          <Text as="p" className="font-medium">Model slots</Text>
          <div className="grid gap-3 md:grid-cols-3">
            {modelSlots.map((slot) => {
              const options = slot.key === "embedding" ? embeddingProviders : chatProviders;
              const slotModel = models[slot.key] ?? { provider: "", model: "" };
              const selectedProvider = slotModel.provider ?? "";
              const selectedModel = slotModel.model ?? "";
              const providerInfo = selectedProvider ? providerByID.get(selectedProvider) : undefined;
              const modelOptions = providerInfo?.recommended_models ?? [];
              const defaultModel = providerInfo?.default_model ?? "";
              const hasOptions = modelOptions.length > 0;
              const isCustomModel = !!selectedModel && !modelOptions.includes(selectedModel) && selectedModel !== defaultModel;
              const safeModelValue = !selectedProvider
                ? ""
                : isCustomModel
                  ? CUSTOM_MODEL
                  : modelOptions.includes(selectedModel)
                    ? selectedModel
                    : defaultModel || "";
              return (
                <div key={slot.key} className="rounded-lg border border-border bg-background p-3 space-y-3">
                  <div>
                    <Text as="p" className="font-medium">{slot.label}</Text>
                    <Text as="p" className="text-xs text-muted-foreground">{slot.description}</Text>
                  </div>

                  <label className="space-y-1 block">
                    <span className="text-xs font-medium text-muted-foreground">Provider</span>
                    <select
                      value={selectedProvider}
                      onChange={(e) => updateModel(slot.key, { provider: e.target.value, model: defaultModelFor(e.target.value) })}
                      className="w-full px-2 py-1.5 text-sm rounded-lg border border-border bg-background"
                    >
                      <option value="">Auto choose configured provider</option>
                      {options.map((p) => <option key={p.provider} value={p.provider}>{p.display_name}</option>)}
                    </select>
                  </label>

                  <label className="space-y-1 block">
                    <span className="text-xs font-medium text-muted-foreground">Model</span>
                    <select
                      value={safeModelValue}
                      disabled={!selectedProvider}
                      onChange={(e) => updateModel(slot.key, { model: e.target.value === CUSTOM_MODEL ? "" : e.target.value })}
                      className="w-full px-2 py-1.5 text-sm rounded-lg border border-border bg-background disabled:opacity-50"
                    >
                      <option value="">{selectedProvider ? "Select a model" : "Choose a provider first"}</option>
                      {hasOptions && modelOptions.map((model) => <option key={model} value={model}>{model}</option>)}
                      {selectedProvider && <option value={CUSTOM_MODEL}>Custom model...</option>}
                    </select>
                  </label>

                  {selectedProvider && (!hasOptions || isCustomModel || (selectedModel === "" && !defaultModel)) && (
                    <input
                      value={selectedModel}
                      onChange={(e) => updateModel(slot.key, { model: e.target.value })}
                      placeholder="Enter custom model id"
                      className="w-full px-2 py-1.5 text-sm rounded-lg border border-border bg-background"
                    />
                  )}
                </div>
              );
            })}
          </div>
        </div>

        <div className="space-y-3">
          <Text as="p" className="font-medium">Task routing</Text>
          <div className="rounded-lg border border-border overflow-hidden">
            {routeRows.map(([task, label]) => (
              <div key={task} className="flex items-center justify-between gap-3 p-3 border-b last:border-b-0 border-border bg-background">
                <Text as="p" className="text-sm">{label}</Text>
                <select
                  value={routing[task] ?? (task.startsWith("embed") ? "embedding" : "cheap")}
                  onChange={(e) => setRouting((prev) => ({ ...prev, [task]: e.target.value }))}
                  className="px-2 py-1.5 text-sm rounded-lg border border-border bg-background"
                >
                  <option value="cheap">Cheap</option>
                  <option value="strong">Strong</option>
                  <option value="embedding">Embedding</option>
                </select>
              </div>
            ))}
          </div>
          <button
            onClick={() => saveRoutes.mutate()}
            disabled={saveRoutes.isPending}
            className="px-4 py-2 text-sm font-medium rounded-lg bg-foreground text-background hover:bg-foreground/85 disabled:opacity-50"
          >
            {saveRoutes.isPending ? "Saving..." : "Save routing"}
          </button>
        </div>

        <div className="space-y-3">
          <div className="flex items-center gap-2">
            <Activity className="h-4 w-4" />
            <Text as="p" className="font-medium">30-day usage</Text>
          </div>
          <div className="rounded-lg border border-border overflow-hidden">
            {(usage ?? []).length === 0 ? (
              <div className="p-3 bg-background text-sm text-muted-foreground">No LLM calls recorded yet.</div>
            ) : usage?.slice(0, 6).map((row) => (
              <div key={`${row.task}-${row.provider}-${row.model}`} className="grid grid-cols-4 gap-2 p-3 border-b last:border-b-0 border-border bg-background text-sm">
                <span>{row.task}</span>
                <span>{row.provider}</span>
                <span className="truncate">{row.model}</span>
                <span>{row.calls} calls · {row.errors} errors</span>
              </div>
            ))}
          </div>
        </div>
      </CardContent>
    </Card>
  );
}

function ChromeExtensionCard() {
  const queryClient = useQueryClient();
  const [newToken, setNewToken] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  // Whether this instance has a packaged extension build to hand out.
  const { data: extDownload } = useQuery({
    queryKey: ["extension-download-status"],
    queryFn: getExtensionDownloadStatus,
  });

  const { data: tokenInfo, isLoading } = useQuery({
    queryKey: ["extension-token"],
    queryFn: getExtensionToken,
  });

  const rotate = useMutation({
    mutationFn: () => rotateExtensionToken(),
    onSuccess: (data) => {
      setNewToken(data.token);
      queryClient.invalidateQueries({ queryKey: ["extension-token"] });
    },
  });

  const revoke = useMutation({
    mutationFn: revokeExtensionToken,
    onSuccess: () => {
      setNewToken(null);
      queryClient.invalidateQueries({ queryKey: ["extension-token"] });
    },
  });

  function copyToken() {
    if (!newToken) return;
    navigator.clipboard.writeText(newToken).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    });
  }

  const hasToken = tokenInfo?.has_token;

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <div className="size-9 shrink-0 rounded-lg border border-border bg-secondary flex items-center justify-center">
            <Puzzle className="h-4 w-4 text-foreground-soft" />
          </div>
          <div>
            <CardTitle>Chrome Extension</CardTitle>
            <CardDescription>
              Passively capture signals while you browse Reddit, X, LinkedIn, and HN.
            </CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {/* Token status */}
        <div className="flex items-center justify-between p-3 rounded-lg border border-border bg-background">
          <div className="flex items-center gap-2">
            <Badge variant={hasToken ? "outline" : "default"} size="sm">
              {isLoading ? "Loading..." : hasToken ? "Active" : "No key"}
            </Badge>
            {hasToken && tokenInfo?.masked_token && (
              <Text as="p" className="text-sm font-mono text-muted-foreground">
                {tokenInfo.masked_token}
              </Text>
            )}
            {hasToken && tokenInfo?.last_used_at && (
              <Text as="p" className="text-xs text-muted-foreground">
                Last used {new Date(tokenInfo.last_used_at).toLocaleDateString()}
              </Text>
            )}
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => rotate.mutate()}
              disabled={rotate.isPending}
              className="px-3 py-1.5 text-sm font-medium rounded-lg border border-border bg-background hover:bg-accent transition-colors disabled:opacity-50"
            >
              {rotate.isPending ? "Generating..." : hasToken ? "Rotate key" : "Generate key"}
            </button>
            {hasToken && (
              <button
                onClick={() => revoke.mutate()}
                disabled={revoke.isPending}
                className="px-3 py-1.5 text-sm font-medium rounded-lg border border-border bg-background text-destructive hover:bg-destructive/10 transition-colors disabled:opacity-50"
              >
                Revoke
              </button>
            )}
          </div>
        </div>

        {/* New token reveal — shown once after generation */}
        {newToken && (
          <div className="p-3 rounded-lg border border-amber-500/50 bg-amber-500/5 space-y-2">
            <div className="flex items-center gap-2 text-amber-600 dark:text-amber-400">
              <AlertTriangle className="h-4 w-4 shrink-0" />
              <Text as="p" className="text-sm font-medium">
                Copy this key now — it won't be shown again.
              </Text>
            </div>
            <div className="flex items-center gap-2">
              <input
                readOnly
                value={newToken}
                className="flex-1 px-2 py-1.5 text-sm font-mono rounded-lg border border-border bg-background text-foreground"
              />
              <button
                onClick={copyToken}
                className="flex items-center gap-1.5 px-3 py-1.5 text-sm font-medium rounded-lg border border-border bg-background hover:bg-accent transition-colors"
              >
                {copied ? <Check className="h-4 w-4 text-green-500" /> : <Copy className="h-4 w-4" />}
                {copied ? "Copied" : "Copy"}
              </button>
            </div>
          </div>
        )}

        {/* Download — there is no Chrome Web Store listing, so the instance
            serves the packaged build it was shipped with. */}
        <div className="space-y-2 pt-1">
          <Text as="p" className="text-sm font-medium">Download</Text>
          {extDownload?.available ? (
            <div className="flex items-center gap-2 flex-wrap">
              <a
                href="/api/v1/extension/download"
                className="inline-flex items-center gap-1.5 px-3 py-1.5 text-sm font-medium rounded-lg bg-foreground text-background hover:bg-foreground/85"
              >
                <Download className="h-3.5 w-3.5" />
                Download extension (.zip)
              </a>
              <Text as="span" className="text-xs text-muted-foreground">
                {extDownload.filename}
                {typeof extDownload.size === "number"
                  ? ` · ${Math.round(extDownload.size / 1024)} KB`
                  : null}
              </Text>
            </div>
          ) : (
            <Text as="p" className="text-sm text-muted-foreground">
              No packaged build on this instance. Build one with{" "}
              <code className="rounded-lg bg-muted px-1 py-0.5">make extension</code>, then reload
              this page.
            </Text>
          )}
        </div>

        {/* Setup instructions */}
        <div className="space-y-2 pt-1">
          <Text as="p" className="text-sm font-medium">Setup</Text>
          <ol className="space-y-1 text-sm text-muted-foreground list-decimal list-inside">
            <li>Download the .zip above and unzip it</li>
            <li>
              Open <code className="rounded-lg bg-muted px-1 py-0.5">chrome://extensions</code>, turn
              on Developer mode, click <strong>Load unpacked</strong>, and select the unzipped
              folder
            </li>
            <li>
              Click the LeadEcho icon to open the side panel, then open its{" "}
              <strong>Settings</strong> tab
            </li>
            <li>Enter your backend URL, and the key from above</li>
            <li>Browse Reddit, X, LinkedIn, or HN — signals are captured automatically</li>
          </ol>
        </div>
      </CardContent>
    </Card>
  );
}

function AccountCard() {
  const { user, logout } = useAuth();
  const rows = [
    ["Name", user?.name || "—"],
    ["Email", user?.email || "—"],
    ["Role", user?.role || "—"],
  ];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Your account</CardTitle>
        <CardDescription>Who is signed in to this workspace.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <dl className="divide-y divide-border rounded-lg border border-border">
          {rows.map(([k, v]) => (
            <div key={k} className="flex items-center justify-between gap-4 px-3 py-2.5 text-sm">
              <dt className="text-muted-foreground">{k}</dt>
              <dd className="truncate font-medium">{v}</dd>
            </div>
          ))}
        </dl>
        <button
          type="button"
          onClick={() => void logout()}
          className="inline-flex items-center gap-1.5 rounded-lg border border-border px-3 py-1.5 text-sm font-medium hover:bg-accent"
        >
          <LogOut className="h-3.5 w-3.5" /> Log out
        </button>
      </CardContent>
    </Card>
  );
}

function SettingsPage() {
  const { data: billing } = useQuery({ queryKey: BILLING_QUERY, queryFn: getBilling, staleTime: 60_000 });
  // Until billing loads, treat the instance as hosted so the AI tab never flashes.
  const hosted = !billing || !!billing.enforced;
  // Hosted AI is paid for with credits; bring-your-own-keys is a self-host setting.
  const tabs = TABS.filter((t) => t.key !== "ai" || !hosted);
  const requested = Route.useSearch().tab;
  const tab: TabKey = requested && tabs.some((t) => t.key === requested) ? requested : "account";

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div>
        <Text as="h2">Settings</Text>
        <Text as="p" className="text-muted-foreground mt-1">
          Your account, plan, connected tools and who can use this workspace.
        </Text>
      </div>

      <nav className="flex gap-1 overflow-x-auto border-b border-border" aria-label="Settings sections">
        {tabs.map((t) => (
          <Link
            key={t.key}
            to="/settings"
            search={{ tab: t.key }}
            className={cn(
              "-mb-px shrink-0 border-b-2 px-3 py-2 text-sm transition-colors",
              tab === t.key
                ? "border-primary-ink font-medium text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground",
            )}
          >
            {t.label}
          </Link>
        ))}
      </nav>

      {/* keyed by tab: a card that crashes takes down only its own tab */}
      <ErrorBoundary key={tab}>
        {tab === "account" && <AccountCard />}
        {tab === "team" && <TeamCard />}
        {tab === "billing" && <BillingCard />}
        {tab === "replies" && <DraftsCard />}
        {tab === "product" && <ProductTypeCard />}
        {tab === "integrations" && (
          <div className="space-y-6">
            <IntegrationsCard />
            <ChromeExtensionCard />
            {/* mcp: workspace API keys + MCP connect */}
            <ApiMcpCard />
          </div>
        )}
        {tab === "ai" && <LLMRouterCard />}
      </ErrorBoundary>
    </div>
  );
}
