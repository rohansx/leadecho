import { useEffect, useState } from "react";
import { isCompanySignal, parseFunding, parseResearch, parseSegmentFit, sourceHost } from "@/lib/research";
import { useQuery, useMutation, useQueryClient, type UseMutationResult } from "@tanstack/react-query";
import { AnimatePresence, motion } from "motion/react";
import {
  ArchiveIcon,
  ArrowLeft,
  ArrowRight,
  CornerDownRight,
  Brain,
  Check,
  CheckCircle2,
  ChevronDown,
  Copy,
  ExternalLink,
  Lightbulb,
  Link2,
  Loader2,
  MessageSquareText,
  Pencil,
  ShieldAlert,
  Sparkles,
  Mail,
} from "lucide-react";
import { MuteAuthorButton } from "@/components/sources/mute-author-button"; // sources
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  approveReply,
  classifyMention,
  createLead,
  createReply,
  draftReply,
  listReplies,
  leadByMention,
  listResponseProfiles,
  updateLeadStage,
  updateMentionStatus,
  updateReplyContent,
} from "@/lib/api";
import { API_BASE_URL, QUERY_KEYS } from "@/lib/constants";
import { TONE_ACT, TONE_DONE, TONE_NEUTRAL, TONE_WARN } from "@/lib/tones";
import { intentLabel, openNeedLabel, platformName, replyState, TAB_LABEL } from "@/lib/labels";
import { rowStrength } from "@/lib/lead-row";
import type { LeadStage, Mention, Reply } from "@/lib/types";
import { STAGES } from "@/lib/pipeline";
import { TagChips, VoteButtons } from "@/components/inbox/intent-tags";
import { SearchRankBadge } from "./search-rank-badge";
import { lastVote, NOT_A_FIT_REASONS, notAFitNote } from "@/lib/lead-vote";
import { leadVerdict, scorerReason, VERDICT_LABEL } from "@/lib/verdict";
import { cn } from "@/lib/utils";
import { MarkPosted } from "@/components/inbox/mark-posted";
import { Person360Tab } from "./person360-tab"; // person360
import { LeadPost } from "./lead-post";
import { SectionHeading } from "./dossier-parts";
import { LeadAssistant } from "./lead-assistant";
import { SubredditRulesBox } from "./subreddit-rules"; // ban-safe
import { companyMismatch, mailtoHref, safeHttpUrl } from "@/lib/outreach";
import { hiringText, leadAge } from "@/lib/lead-age";
import { leadFacts } from "@/lib/lead-facts";

/** A hiring signal's text with the posting's real age in place of "this week". */
function signalText(mention: Mention, text: string): string {
  return mention.platform_metadata?.signal === "hiring" ? hiringText(text, mention, new Date()) : text;
}

const awarenessLabels: Record<string, string> = {
  problem_aware: "Problem aware",
  solution_aware: "Solution aware",
  product_aware: "Product aware",
  purchase_ready: "Purchase ready",
};

function timeAgo(dateStr: string): string {
  const diff = Date.now() - new Date(dateStr).getTime();
  const hours = Math.floor(diff / (1000 * 60 * 60));
  if (hours < 1) return "just now";
  if (hours < 24) return `${hours}h ago`;
  return `${Math.floor(hours / 24)}d ago`;
}

function SignalRow({ label, value }: { label: string; value: React.ReactNode }) {
  if (value == null || value === "") return null;
  return (
    <div className="flex items-start justify-between gap-4 py-2 text-sm border-b border-border last:border-0">
      <span className="text-muted-foreground shrink-0">{label}</span>
      <span className="text-right text-foreground-soft">{value}</span>
    </div>
  );
}

function OverviewTab({
  mention,
  onFeedback,
  onOpenPerson,
  notAFit,
}: {
  mention: Mention;
  onFeedback: (status: "spam" | "archived", reason?: string) => void;
  onOpenPerson: () => void;
  notAFit: NotAFitMutation;
}) {
  const queryClient = useQueryClient();
  const [localDraft, setDraft] = useState<Awaited<ReturnType<typeof draftReply>> | null>(null);
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);
  const [editing, setEditing] = useState(false);
  const [editText, setEditText] = useState("");
  const [editError, setEditError] = useState<string | null>(null);
  const [destinationURL, setDestinationURL] = useState("");
  const [approveError, setApproveError] = useState<string | null>(null);
  const [manualReply, setManualReply] = useState("");
  const [manualError, setManualError] = useState<string | null>(null);

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: [QUERY_KEYS.mentions] });
    queryClient.invalidateQueries({ queryKey: [QUERY_KEYS.mentionCounts] });
    queryClient.invalidateQueries({ queryKey: [QUERY_KEYS.mentionQueueCounts] });
    queryClient.invalidateQueries({ queryKey: [QUERY_KEYS.mentionTierCounts] });
    queryClient.invalidateQueries({ queryKey: [QUERY_KEYS.replies, mention.id] });
    queryClient.invalidateQueries({ queryKey: [QUERY_KEYS.scoringPrecision] });
  };

  const classifyMutation = useMutation({
    mutationFn: () => classifyMention(mention.id),
    onSuccess: invalidate,
  });

  // voice: optional response profile; "" = workspace default
  const [profileId, setProfileId] = useState("");
  const { data: voices = [] } = useQuery({
    queryKey: [QUERY_KEYS.responseProfiles],
    queryFn: listResponseProfiles,
  });

  const draftMutation = useMutation({
    mutationFn: () => draftReply(mention.id, profileId || undefined),
    onSuccess: (data) => {
      setDraft(data);
      invalidate();
    },
  });

  const markRepliedMutation = useMutation({
    mutationFn: () => updateMentionStatus(mention.id, "replied"),
    onSuccess: invalidate,
  });

  const manualMutation = useMutation({
    mutationFn: (content: string) => createReply(mention.id, content),
    onSuccess: (reply) => {
      setDraft((prev) =>
        prev
          ? { ...prev, reply, should_reply: true }
          : { reply, should_reply: true, status: "done", reason: "" } as Awaited<ReturnType<typeof draftReply>>,
      );
      setManualReply("");
      setManualError(null);
      invalidate();
    },
    onError: (err) => {
      setManualError(err instanceof Error ? err.message : "Failed to create draft");
    },
  });

  const handleManualDraft = () => {
    if (!manualReply.trim()) return;
    setManualError(null);
    manualMutation.mutate(manualReply.trim());
  };

  const approveMutation = useMutation({
    // ban-safe: no tracked link appended where the subreddit bans links.
    mutationFn: ({ replyId, appendLink }: { replyId: string; appendLink: boolean }) =>
      approveReply(replyId, {
        destination_url: destinationURL.trim() || undefined,
        append_short_url: appendLink,
      }),
    onSuccess: (reply) => {
      setApproveError(null);
      setDraft((prev) => (prev ? { ...prev, reply, should_reply: true } : prev));
      invalidate();
    },
    onError: (err: Error) => setApproveError(err.message),
  });

  const handleCopy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopyFailed(false);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // Clipboard blocked: say so; the text is on screen to copy by hand.
      setCopyFailed(true);
    }
  };

  const editMutation = useMutation({
    mutationFn: (content: string) => updateReplyContent(draft!.reply!.id, content),
    onSuccess: (reply) => {
      setDraft((prev) => ({ ...(prev ?? { should_reply: true, status: "done", reason: "" }), reply }) as Awaited<ReturnType<typeof draftReply>>);
      setEditing(false);
      invalidate();
    },
    onError: (err: Error) => setEditError(err.message || "Couldn't save your edit"),
  });

  // A draft saved earlier (by a workflow, the digest or a hiring signal) shows
  // without the user asking for a new one.
  const { data: savedReplies } = useQuery({
    queryKey: [QUERY_KEYS.replies, mention.id],
    queryFn: () => listReplies(mention.id),
  });
  const savedDraft = savedReplies?.find((r: Reply) => r.status === "draft");
  const draft =
    localDraft ??
    (savedDraft
      ? ({ reply: savedDraft, should_reply: true, status: "done", reason: "" } as Awaited<ReturnType<typeof draftReply>>)
      : null);
  // A hiring signal or prospect is a company, not a post: there is nothing to reply to,
  // and its draft is a first message to the contact.
  const companySignal = isCompanySignal(mention.platform_metadata);

  const signalCompany = (mention.platform_metadata as { company?: string } | null)?.company;
  const contactMismatch = companySignal && companyMismatch(signalCompany, mention.person?.company);

  const profileUrl = safeHttpUrl(mention.person?.linkedin_url) ?? safeHttpUrl(mention.author_profile_url);

  // One primary action per view: for a company signal with an email it is
  // "Open in email"; otherwise approving the draft.
  const emailPrimary = companySignal && !!mention.person?.email;

  const replyBody = draft?.reply
    ? draft.reply.edited_content ?? draft.reply.content
    : "";
  // ban-safe: the list endpoint carries the subreddit rules and warnings; a
  // fresh draft picks them up once the list refetches.
  const ruleReply = savedReplies?.find((r: Reply) => r.id === draft?.reply?.id) ?? draft?.reply;
  const communityRules = ruleReply?.community_rules;
  // A link in the reply would break the rules (mirrors subrules.BlocksLinks).
  const linksBlocked = !!communityRules && (communityRules.self_promo === "banned" || communityRules.links_allowed === false);

  const postHref = companySignal ? null : safeHttpUrl(mention.url);
  const replied = mention.status === "replied" || markRepliedMutation.isSuccess;
  const iReplied = replied ? (
    <span className={cn("inline-flex h-7 items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium", TONE_DONE)} role="status">
      <Check className="h-3.5 w-3.5" />
      {replyState("posted")}
    </span>
  ) : (
    <Button size="sm" variant="outline" onClick={() => markRepliedMutation.mutate()} disabled={markRepliedMutation.isPending}>
      {markRepliedMutation.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />}
      I replied
    </Button>
  );
  const statusTone = (s: string) => (s === "draft" ? TONE_ACT : s === "posted" ? TONE_DONE : s === "failed" ? TONE_WARN : TONE_NEUTRAL);
  const draftStyle = draft ? [draft.tone, draft.template_style?.replace(/_/g, " "), draft.awareness_level && (awarenessLabels[draft.awareness_level] ?? draft.awareness_level)].filter(Boolean).join(" · ") : "";

  // A new draft (Redraft, another lead) closes the editor: Save would write
  // the old text over it.
  const draftId = draft?.reply?.id;
  useEffect(() => {
    setEditing(false);
  }, [draftId]);

  const startEdit = () => {
    setEditText(replyBody);
    setEditError(null);
    setEditing(true);
  };

  return (
    <div className="space-y-6 min-w-0">
      <LeadPost mention={mention} onOpenPerson={onOpenPerson} />

      <WorthIt mention={mention} notAFit={notAFit} />

      <section className="min-w-0">
        <SectionHeading icon={CornerDownRight}>{companySignal ? "Your first message" : "Your reply"}</SectionHeading>
        <div className="mb-3 flex flex-wrap items-center gap-1.5">
          {!mention.intent && (
            <Button size="sm" variant="ghost" onClick={() => classifyMutation.mutate()} disabled={classifyMutation.isPending}>
              {classifyMutation.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Brain className="h-3.5 w-3.5" />}
              Classify
            </Button>
          )}
          {!companySignal && (
            // Primary until there is a draft; then the draft card's action is.
            <Button size="sm" variant={draft ? "ghost" : "accent"} onClick={() => draftMutation.mutate()} disabled={draftMutation.isPending}>
              {draftMutation.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
              {draft?.reply ? "Redraft" : "Draft reply"}
            </Button>
          )}
          {voices.length > 1 && (
            <select
              aria-label="Reply voice"
              value={profileId}
              onChange={(e) => setProfileId(e.target.value)}
              className="h-7 rounded-lg border border-border bg-card px-2 text-xs text-foreground"
            >
              <option value="">Default voice</option>
              {voices.map((v) => (
                <option key={v.id} value={v.id}>{v.name}</option>
              ))}
            </select>
          )}
          {/* With a reply in the card, "I replied" sits next to it instead. */}
          {!draft?.reply && iReplied}
          {mention.status !== "spam" && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => onFeedback("spam", "Marked spam from inbox")}
              className="ml-auto text-muted-foreground hover:text-destructive"
            >
              <ShieldAlert className="h-3.5 w-3.5" />
              Spam
            </Button>
          )}
        </div>
        {markRepliedMutation.isError && (
          <p role="alert" className="mb-2 text-xs text-destructive">
            Couldn't mark it replied ({markRepliedMutation.error.message || "network error"}).
          </p>
        )}

        {!draft && (
          <p className="rounded-xl border border-dashed border-border p-4 text-sm text-muted-foreground">
            {companySignal
              ? "No message drafted yet."
              : `No reply drafted yet. Draft one to answer @${mention.author_username ?? "them"}, or say you replied if you answered elsewhere.`}
          </p>
        )}

      <AnimatePresence>
        {draft && (
          <motion.div
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: "auto" }}
            exit={{ opacity: 0, height: 0 }}
            transition={{ duration: 0.15 }}
            className="overflow-hidden"
          >
            <div
              className={cn(
                "rounded-xl p-4 space-y-3 min-w-0",
                draft.reply && draft.should_reply !== false && !replied
                  ? "relative overflow-hidden border border-primary/40 bg-accent-soft/40 pl-5"
                  : "glass-card",
              )}
            >
              {draft.reply && draft.should_reply !== false && !replied && <span className="absolute inset-y-0 left-0 w-1 bg-primary" aria-hidden />}
              {draft.status === "queued" && !draft.reply ? (
                <>
                  <div className="text-sm font-medium mb-1">Draft queued</div>
                  <p className="text-sm text-foreground-soft">
                    The drafter is working on this in the background. It will appear here shortly —
                    reopen the mention to refresh.
                  </p>
                </>
              ) : draft.should_reply === false ? (
                <>
                  <div className="text-sm font-medium mb-1">Not worth replying</div>
                  <p className="text-sm text-foreground-soft">{draft.reason}</p>
                  <div className="pt-2 border-t border-border/50">
                    <p className="text-xs text-muted-foreground mb-2">
                      Still want to reply? You can draft one manually.
                    </p>
                    <div className="flex gap-2">
                      <textarea
                        value={manualReply}
                        onChange={(e) => setManualReply(e.target.value)}
                        placeholder="Type your reply..."
                        aria-label="Your reply"
                        className="flex-1 min-h-[80px] px-3 py-2 text-sm rounded-lg border border-border bg-background text-foreground resize-y"
                      />
                    </div>
                    <div className="flex gap-2 mt-2">
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => handleManualDraft()}
                        disabled={!manualReply.trim() || manualMutation.isPending}
                      >
                        {manualMutation.isPending ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <MessageSquareText className="h-3.5 w-3.5" />
                        )}
                        Create draft
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setManualReply("")}
                      >
                        Clear
                      </Button>
                    </div>
                    {manualError && (
                      <p className="text-xs text-destructive mt-1">{manualError}</p>
                    )}
                  </div>
                </>
              ) : draft.reply ? (
                <>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-sm font-semibold text-foreground break-words">
                        {companySignal
                          ? `To ${mention.person?.name || signalCompany || "the contact"}`
                          : `Reply to @${mention.author_username ?? "them"}`}
                      </p>
                      {/* Once you replied, the card says so; the draft's own status no longer matters. */}
                      <span className={cn("rounded-full px-2 py-0.5 text-xs font-medium", replied ? TONE_DONE : statusTone(draft.reply.status))}>
                        {replyState(replied ? "posted" : draft.reply.status)}
                      </span>
                    </div>
                    {draftStyle && <p className="text-xs text-muted-foreground">{draftStyle}</p>}
                  </div>
                  {contactMismatch && (
                    <p role="alert" className={cn("rounded-lg px-3 py-2 text-xs", TONE_WARN)}>
                      Check this contact before sending: their profile lists {mention.person?.company}, not {signalCompany}. They may have moved, or this may be a different person.
                    </p>
                  )}
                  {communityRules && draft.reply.status === "draft" && !replied && (
                    <SubredditRulesBox rules={communityRules} warnings={ruleReply?.rule_warnings} />
                  )}
                  {mention.platform === "hackernews" && draft.reply.status === "draft" && !replied && (
                    <p className="text-xs text-muted-foreground">
                      HN removes comments that read as AI-written. Use this as notes and write the reply yourself.
                    </p>
                  )}
                  {editing ? (
                    <div className="space-y-2">
                      <textarea
                        value={editText}
                        onChange={(e) => setEditText(e.target.value)}
                        aria-label="Edit your reply"
                        className="w-full min-h-[140px] rounded-lg border border-border bg-background px-3 py-2 text-sm leading-relaxed text-foreground resize-y"
                      />
                      <div className="flex flex-wrap gap-2">
                        <Button size="sm" variant="outline" onClick={() => editMutation.mutate(editText.trim())} disabled={!editText.trim() || editMutation.isPending}>
                          {editMutation.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />}
                          Save
                        </Button>
                        <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>
                          Cancel
                        </Button>
                      </div>
                      {editError && <p role="alert" className="text-xs text-destructive">{editError}</p>}
                    </div>
                  ) : (
                    <p className="rounded-lg bg-card/80 px-3.5 py-3 text-sm leading-relaxed text-foreground whitespace-pre-wrap break-words">{replyBody}</p>
                  )}

                  {/* One primary action: open the post with the reply copied, or the email. */}
                  <div className="flex flex-wrap items-center gap-1.5">
                    {emailPrimary && mention.person?.email && (
                      <a
                        href={mailtoHref(mention.person.email, replyBody)}
                        className="inline-flex h-7 items-center gap-1.5 rounded-lg bg-primary px-2.5 text-xs font-medium text-primary-foreground hover:bg-primary-hover focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40"
                      >
                        <Mail className="h-3.5 w-3.5" />
                        Open in email
                      </a>
                    )}
                    {postHref && !editing && (
                      // The link opens the post itself (a real click, so no popup
                      // blocker); the copy starts in the same click, while this tab
                      // still has focus.
                      <a
                        href={postHref}
                        target="_blank"
                        rel="noopener noreferrer"
                        onClick={() => void handleCopy(replyBody)}
                        className={cn(
                          "inline-flex h-7 items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40",
                          replied ? "border border-border bg-card text-foreground hover:bg-accent" : "bg-primary text-primary-foreground shadow-xs hover:bg-primary-hover",
                        )}
                      >
                        {copied ? <Check className="h-3.5 w-3.5" /> : <ExternalLink className="h-3.5 w-3.5" />}
                        {copied ? "Copied, post opened" : "Copy & open post"}
                      </a>
                    )}
                    {iReplied}
                    {companySignal && profileUrl && (
                      <a
                        href={profileUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex h-7 items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium text-foreground hover:bg-accent"
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                        LinkedIn profile
                      </a>
                    )}
                    {!postHref && (
                      <Button size="sm" variant="ghost" onClick={() => handleCopy(replyBody)}>
                        {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                        {copied ? "Copied" : "Copy"}
                      </Button>
                    )}
                    {draft.reply.status === "draft" && !editing && !replied && (
                      <Button size="sm" variant="ghost" onClick={startEdit}>
                        <Pencil className="h-3.5 w-3.5" />
                        Edit
                      </Button>
                    )}
                  </div>
                  {copyFailed && (
                    <p role="alert" className="text-xs text-destructive">
                      Couldn't copy (your browser blocked it). Select the reply above and copy it by hand.
                    </p>
                  )}

                  {draft.reply.status === "draft" && !replied && !editing && (
                    <details className="group border-t border-primary/20 pt-3">
                      <summary className="flex cursor-pointer select-none items-center gap-1.5 rounded text-xs font-medium text-foreground-soft hover:text-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40">
                        <Link2 className="h-3.5 w-3.5" />
                        Track clicks and send with the Chrome extension
                        <ChevronDown className="h-3.5 w-3.5 transition-transform group-open:rotate-180" aria-hidden />
                      </summary>
                      <div className="mt-2 space-y-2">
                        <Input
                          value={destinationURL}
                          onChange={(e) => setDestinationURL(e.target.value)}
                          placeholder="https://yoursite.com/signup"
                          aria-label="Your page to track (optional)"
                          className="h-9 text-sm"
                        />
                        <p className="text-[11px] text-muted-foreground">
                          {linksBlocked
                            ? "This subreddit does not allow promotional links, so approving tracks the URL without adding a link to the reply, and queues the reply for the Chrome extension."
                            : "Approving creates a tracked short link (it replaces your product URL, or is added when the reply names your product) and queues the reply for the Chrome extension."}
                        </p>
                        {approveError && (
                          <p className="text-xs text-destructive">{approveError}</p>
                        )}
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => approveMutation.mutate({ replyId: draft.reply!.id, appendLink: !linksBlocked })}
                          disabled={approveMutation.isPending}
                        >
                          {approveMutation.isPending ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : (
                            <CheckCircle2 className="h-3.5 w-3.5" />
                          )}
                          Approve for posting
                        </Button>
                      </div>
                    </details>
                  )}

                  {draft.reply.status === "approved" && (
                    <div className="rounded-lg border border-border px-3 py-2 text-xs text-foreground-soft">
                      Approved: waiting in the extension's send queue.
                      {draft.reply.short_url && (
                        <button
                          type="button"
                          className="ml-2 text-foreground underline underline-offset-2 cursor-pointer"
                          onClick={() =>
                            handleCopy(
                              draft.reply!.short_url!.startsWith("http")
                                ? draft.reply!.short_url!
                                : `${API_BASE_URL}${draft.reply!.short_url}`,
                            )
                          }
                        >
                          Copy tracked link
                        </button>
                      )}
                      <MarkPosted
                        reply={draft.reply}
                        onPosted={(reply) => setDraft((prev) => (prev ? { ...prev, reply } : prev))}
                      />
                    </div>
                  )}

                  {draft.reply.status === "posted" && (
                    <div className={cn("rounded-lg px-3 py-2 text-xs", TONE_DONE)}>
                      You posted it. Clicks and sign-ups show under Analytics → Replies that paid off.
                    </div>
                  )}
                </>
              ) : null}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
        <StageControl mention={mention} replied={replied} />
      </section>
      <LeadAssistant key={mention.id} mention={mention} />
    </div>
  );
}

function ThreadTab({ mentionId }: { mentionId: string }) {
  const { data: replies, isLoading } = useQuery({
    queryKey: [QUERY_KEYS.replies, mentionId],
    queryFn: () => listReplies(mentionId),
  });

  if (isLoading) return <div className="text-sm text-muted-foreground py-8 text-center">Loading thread…</div>;

  if (!replies || replies.length === 0) {
    return (
      <div className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
        <MessageSquareText className="h-5 w-5 mx-auto mb-2 opacity-50" />
        No replies logged yet. Draft one above; once you post it, it shows up here.
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {replies.map((r: Reply) => (
        <div key={r.id} className="glass-card rounded-xl p-4">
          <div className="flex items-center gap-2 text-xs text-muted-foreground mb-1.5">
            <span className="rounded-full bg-muted px-2 py-0.5 capitalize">{r.status}</span>
            {r.template_style && <span>{r.template_style.replace(/_/g, " ")}</span>}
            {r.short_url && <span className="truncate max-w-[140px]">{r.short_url}</span>}
            <span className="ml-auto">{timeAgo(r.created_at)}</span>
          </div>
          <p className="text-sm leading-relaxed whitespace-pre-wrap break-words min-w-0">{r.edited_content ?? r.content}</p>
        </div>
      ))}
    </div>
  );
}

// A prospect has no post behind it: this says which customer segment it was
// picked for and what in its description matched.
function SegmentFitPanel({ mention }: { mention: Mention }) {
  const fit = parseSegmentFit(mention.platform_metadata);
  if (!fit) return null;
  return (
    <div className="glass-card rounded-xl p-5">
      <h5 className="text-xs font-medium uppercase tracking-wide text-muted-foreground mb-2">Why this company</h5>
      <p className="text-sm leading-relaxed">
        <span className="font-medium">Fits your segment “{fit.segment}”</span>
        {fit.reason && <>: {fit.reason}</>}
      </p>
    </div>
  );
}

// The round behind a funding lead (or raised by a hiring lead's company),
// with the page that announced it.
function FundingPanel({ mention }: { mention: Mention }) {
  const round = parseFunding(mention.platform_metadata);
  if (!round) return null;
  return (
    <div className="glass-card rounded-xl p-5">
      <h5 className="text-xs font-medium uppercase tracking-wide text-muted-foreground mb-2">Funding</h5>
      <p className="text-sm leading-relaxed">
        <span className="font-medium">{round.label}</span>
        {round.date && <span className="text-foreground-soft"> · announced {round.date}</span>}
        {round.url && (
          <>
            {" "}
            <a href={round.url} target="_blank" rel="noreferrer noopener" className="whitespace-nowrap text-xs text-primary-ink underline underline-offset-2">
              {sourceHost(round.url)}
            </a>
          </>
        )}
      </p>
    </div>
  );
}

function ResearchPanel({ mention }: { mention: Mention }) {
  const research = parseResearch(mention.platform_metadata);
  if (!research) return null;
  return (
    <div className="glass-card rounded-xl p-5">
      <h5 className="text-xs font-medium uppercase tracking-wide text-muted-foreground mb-2">About the company</h5>
      {research.whatTheyDo && <p className="text-sm leading-relaxed">{research.whatTheyDo}</p>}
      {research.whyNow && (
        <div className="mt-3 border-t border-border pt-3">
          <div className="text-xs text-muted-foreground">Why now</div>
          <p className="mt-0.5 text-sm leading-relaxed">{research.whyNow}</p>
        </div>
      )}
      {research.hook && (
        <div className="mt-3 border-t border-border pt-3">
          <div className="text-xs text-muted-foreground">A way in</div>
          <p className="mt-0.5 text-sm leading-relaxed">{research.hook}</p>
        </div>
      )}
      {research.facts.length > 0 && (
        <ul className="mt-3 space-y-2 border-t border-border pt-3">
          {research.facts.map((f) => (
            <li key={f.url + f.text} className="text-sm leading-relaxed text-foreground-soft">
              {f.text}{" "}
              <a href={f.url} target="_blank" rel="noreferrer noopener" className="whitespace-nowrap text-xs text-muted-foreground underline underline-offset-2 hover:text-foreground">
                {sourceHost(f.url)}
              </a>
            </li>
          ))}
        </ul>
      )}
      <p className="mt-3 text-xs text-muted-foreground">
        Found by searching the public web when this lead was confirmed. The summary above the line is written by AI from the sources below it: check a fact at its
        source before you quote it.
      </p>
    </div>
  );
}

/** The facts behind the call: score, reasoning, who, tags. Folded under "Details". */
function SignalsPanel({ mention }: { mention: Mention }) {
  const meta = mention.platform_metadata as Record<string, unknown>;
  const subreddit = typeof meta?.subreddit === "string" ? meta.subreddit : null;
  const feedback = mention.scoring_metadata?.last_feedback as
    | { label?: string; reason?: string }
    | undefined;
  const reasoning = typeof mention.scoring_metadata?.reasoning === "string" ? mention.scoring_metadata.reasoning : null;
  const need = openNeedLabel(mention.scoring_metadata?.open_need);
  const whyNow = typeof mention.scoring_metadata?.why_now === "string" ? mention.scoring_metadata.why_now : null;

  return (
    <div className="min-w-0">
      {reasoning && <p className="mb-3 text-sm leading-relaxed text-foreground-soft">{signalText(mention, reasoning)}</p>}
      <SignalRow label="What they need" value={need} />
      <SignalRow label="Why now" value={whyNow} />
      <SignalRow label="Platform" value={platformName(mention.platform)} />
      {subreddit && <SignalRow label="Community" value={subreddit} />}
      <SignalRow label="Author" value={mention.author_username ? `@${mention.author_username}` : null} />
      <SignalRow label="Karma" value={mention.author_karma} />
      <SignalRow
        label="Account age"
        value={mention.author_account_age_days != null ? `${mention.author_account_age_days}d` : null}
      />
      <SignalRow label="What they're doing" value={mention.intent ? intentLabel(mention.intent) : null} />
      <SignalRow
        label="Lead score"
        value={
          mention.relevance_score != null ? (
            <span className="font-medium text-foreground tabular-nums">{mention.relevance_score.toFixed(1)} / 10</span>
          ) : null
        }
      />
      {leadFacts(mention.scoring_metadata).map((f) => (
        <SignalRow key={f.name} label={f.name} value={f.value} />
      ))}
      {feedback?.label && (
        <SignalRow
          label="Your feedback"
          value={`${feedback.label}${feedback.reason ? ` — ${feedback.reason}` : ""}`}
        />
      )}
      {(mention.intent_tags?.length ?? 0) > 0 && (
        <div className="pt-2">
          <div className="text-xs text-muted-foreground mb-1.5">Signals in the post</div>
          <TagChips tags={mention.intent_tags} sentiment={mention.sentiment} max={13} />
        </div>
      )}
      {mention.keyword_matches?.length > 0 && (
        <div className="pt-2">
          <div className="text-xs text-muted-foreground mb-1.5">Found by your keywords</div>
          <div className="flex flex-wrap gap-1">
            {mention.keyword_matches.map((k) => (
              <span key={k} className={cn("text-xs rounded-full px-2 py-0.5", TONE_NEUTRAL)}>
                {k}
              </span>
            ))}
          </div>
        </div>
      )}
      <div className="pt-2">
        <SearchRankBadge meta={mention.platform_metadata} />
      </div>
    </div>
  );
}

/**
 * "Why it's worth it": one plain sentence (the verdict, else why now, else the
 * scorer's reason) with the lead's strength in one word. The numbers and the
 * facts behind it fold under "Details".
 */
function WorthIt({ mention, notAFit }: { mention: Mention; notAFit: NotAFitMutation }) {
  const verdict = leadVerdict(mention);
  const whyNow = typeof mention.scoring_metadata?.why_now === "string" ? mention.scoring_metadata.why_now.trim() : "";
  const sentence =
    verdict?.headline || whyNow || scorerReason(mention) || openNeedLabel(mention.scoring_metadata?.open_need) || intentLabel(mention.intent);
  const strength = rowStrength(mention, lastVote(mention));
  return (
    <section className="min-w-0">
      <SectionHeading icon={Lightbulb}>Why it's worth it</SectionHeading>
      <div className="glass-card rounded-xl p-4 min-w-0">
        <p className="text-sm leading-relaxed text-foreground break-words">
          <span className="font-semibold">
            {strength}
            {verdict && ` · ${VERDICT_LABEL[verdict.call]}`}.
          </span>{" "}
          {signalText(mention, sentence)}
        </p>
        <div className="mt-3 border-t border-border pt-3">
          <NotALead mention={mention} notAFit={notAFit} />
        </div>
        <details className="group mt-3">
          <summary className="inline-flex cursor-pointer select-none items-center gap-1 rounded text-xs font-medium text-muted-foreground hover:text-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40">
            Details
            <ChevronDown className="h-3.5 w-3.5 transition-transform group-open:rotate-180" aria-hidden />
          </summary>
          <div className="mt-3 space-y-3">
            {verdict && verdict.reasons.length > 0 && (
              <ul className="space-y-0.5 text-sm text-foreground-soft">
                {verdict.reasons.map((r, i) => (
                  <li key={`${i}-${r}`} className="before:mr-1.5 before:content-['·']">{r}</li>
                ))}
              </ul>
            )}
            <SignalsPanel mention={mention} />
          </div>
        </details>
      </div>
    </section>
  );
}

/**
 * Where the lead stands (to reply, replied, in conversation, won, not a fit).
 * A post becomes a pipeline lead the first time its stage is set here.
 */
function StageControl({ mention, replied }: { mention: Mention; replied: boolean }) {
  const queryClient = useQueryClient();
  const key = [QUERY_KEYS.leadByMention, mention.id];
  const { data: lead, isLoading, isError } = useQuery({ queryKey: key, queryFn: () => leadByMention(mention.id) });
  const move = useMutation({
    mutationFn: (stage: LeadStage) =>
      lead
        ? updateLeadStage(lead.id, stage)
        : createLead({
            mention_id: mention.id,
            stage,
            username: mention.author_username,
            platform: mention.platform,
            profile_url: mention.author_profile_url,
            contact_name: mention.person?.name ?? null,
          }),
    onSuccess: (l) => {
      queryClient.setQueryData(key, l);
      for (const k of [QUERY_KEYS.mentions, QUERY_KEYS.mentionQueueCounts, "leads", "leadCounts", "analytics-funnel", "analytics-overview"]) {
        queryClient.invalidateQueries({ queryKey: [k] });
      }
    },
  });
  if (isLoading || isError) return null;
  // No pipeline entry yet: say what the post's own status says.
  const value = lead?.stage ?? (replied ? "qualified" : "prospect");
  return (
    <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      <label htmlFor={`stage-${mention.id}`}>Where it stands</label>
      <select
        id={`stage-${mention.id}`}
        value={value}
        disabled={move.isPending}
        onChange={(e) => move.mutate(e.target.value as LeadStage)}
        className="h-7 rounded-lg border border-border bg-card px-2 text-xs text-foreground focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40"
      >
        {STAGES.map((s) => (
          <option key={s.key} value={s.key}>{s.label}</option>
        ))}
      </select>
      {move.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden />}
      {move.isError && (
        <span role="alert" className="text-destructive">Couldn't save ({move.error.message || "network error"}).</span>
      )}
    </div>
  );
}

/** Down vote with a reason, then archive with it: one sequence, owned by the inbox page. */
export type NotAFitMutation = UseMutationResult<void, Error, { mentionId: string; note: string }>;

/**
 * Lead / Not a lead (also y / n anywhere on the page). After "Not a lead", a
 * reason chip re-sends the vote with that note and archives the lead with it,
 * then moves on if this lead is still open.
 */
function NotALead({ mention, notAFit }: { mention: Mention; notAFit: NotAFitMutation }) {
  const mine = notAFit.variables?.mentionId === mention.id;
  const busy = notAFit.isPending && mine;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <p className="text-xs text-muted-foreground">Is this someone you want? LeadEcho finds more like your yes votes.</p>
        <VoteButtons key={mention.id} mention={mention} shortcuts />
      </div>
      {lastVote(mention) === "down" && mention.status !== "archived" && (
        <div role="group" aria-label="Why not? Archives the lead" className="flex flex-wrap items-center gap-1">
          <span className="text-xs text-muted-foreground">Why not?</span>
          {NOT_A_FIT_REASONS.map((r) => (
            <button
              key={r}
              type="button"
              onClick={() => !busy && notAFit.mutate({ mentionId: mention.id, note: notAFitNote(r) })}
              aria-disabled={busy}
              title={`Not a lead: ${r.toLowerCase()}. Archives it.`}
              className="rounded-full border border-border bg-card px-2.5 py-0.5 text-xs text-foreground-soft hover:bg-accent focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40 cursor-pointer aria-disabled:opacity-50 aria-disabled:cursor-wait"
            >
              {busy && notAFit.variables?.note === notAFitNote(r) ? <Loader2 className="inline h-3 w-3 animate-spin" /> : r}
            </button>
          ))}
          {notAFit.isError && mine && (
            <span role="alert" className="text-xs text-destructive">
              {notAFit.error.message || "Failed to save"}
            </span>
          )}
        </div>
      )}
    </div>
  );
}

/** A folded section. Content mounts only while open, so closed folds fetch nothing. */
function Fold({
  id,
  title,
  open,
  onToggle,
  children,
}: {
  id: string;
  title: string;
  open: boolean;
  onToggle: (open: boolean) => void;
  children: React.ReactNode;
}) {
  return (
    <details
      id={id}
      open={open}
      // The browser toggles first; only report a change, or setting `open` loops.
      onToggle={(e) => e.currentTarget.open !== open && onToggle(e.currentTarget.open)}
      className="group scroll-mt-4 rounded-xl border border-border min-w-0"
    >
      <summary className="flex cursor-pointer select-none items-center justify-between gap-2 rounded-xl px-4 py-3 text-sm font-medium text-foreground hover:bg-accent/50 focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40">
        {title}
        <ChevronDown className="h-4 w-4 text-muted-foreground transition-transform group-open:rotate-180" aria-hidden />
      </summary>
      {open && <div className="min-w-0 px-4 pb-4">{children}</div>}
    </details>
  );
}

/** ?tab= names the open fold: "person360" = About them, "thread" = Full thread. */
export type DetailTab = "overview" | "person360" | "thread";

export function LeadDetail({
  mention,
  onPrev,
  onNext,
  hasPrev,
  hasNext,
  onArchive,
  archiving,
  onFeedback,
  feedbackPending,
  notAFit,
  tab = "overview",
  onTabChange,
}: {
  mention: Mention | null;
  onPrev: () => void;
  onNext: () => void;
  hasPrev: boolean;
  hasNext: boolean;
  onArchive: () => void;
  archiving: boolean;
  onFeedback: (status: "spam" | "archived", reason?: string) => void;
  feedbackPending: boolean;
  notAFit: NotAFitMutation;
  /** The open fold; kept in the URL (?tab=) so a username can link to "About them". */
  tab?: DetailTab;
  onTabChange: (tab: DetailTab) => void;
}) {
  const setTab = onTabChange;
  const mentionId = mention?.id;
  // A deep link or the author's name opens a fold: bring it into view.
  useEffect(() => {
    if (tab !== "overview") document.getElementById(`lead-${tab}`)?.scrollIntoView({ block: "start", behavior: "smooth" });
  }, [tab, mentionId]);

  if (!mention) {
    return (
      <section className="flex-1 flex items-center justify-center p-6 text-center text-sm text-muted-foreground">
        Pick a lead to see their post, why it's worth it and your reply.
      </section>
    );
  }

  const fold = (t: Exclude<DetailTab, "overview">) => ({
    id: `lead-${t}`,
    title: TAB_LABEL[t],
    open: tab === t,
    onToggle: (open: boolean) => setTab(open ? t : "overview"),
  });

  return (
    <section className="flex-1 flex flex-col h-full overflow-hidden">
      <div className="flex items-center gap-3 px-4 md:px-6 h-14 border-b border-border shrink-0">
        <div className="min-w-0 text-sm text-muted-foreground truncate">
          <b className="font-medium text-foreground">{platformName(mention.platform)}</b> · {leadAge(mention, new Date())}
          {mention.status === "spam" && (
            <span className={cn("ml-2 rounded-full px-2 py-0.5 text-[10px] uppercase tracking-wide", TONE_WARN)}>
              spam
            </span>
          )}
        </div>
        <div className="ml-auto flex shrink-0 items-center gap-1.5">
          <button
            type="button"
            onClick={onPrev}
            disabled={!hasPrev}
            aria-label="Previous lead"
            className="h-7 w-7 rounded-md border border-border hover:bg-accent disabled:opacity-40 disabled:cursor-not-allowed flex items-center justify-center cursor-pointer focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onNext}
            disabled={!hasNext}
            aria-label="Next lead"
            className="h-7 w-7 rounded-md border border-border hover:bg-accent disabled:opacity-40 disabled:cursor-not-allowed flex items-center justify-center cursor-pointer focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40"
          >
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onArchive}
            disabled={archiving || feedbackPending}
            className="h-7 w-7 rounded-md border border-border hover:bg-accent flex items-center justify-center cursor-pointer focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-ring/40"
            aria-label="Archive"
            title="Archive"
          >
            <ArchiveIcon className="h-3.5 w-3.5" />
          </button>
          <MuteAuthorButton key={mention.id} mention={mention} />
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-4 md:p-6 grid grid-cols-[minmax(0,1fr)] lg:grid-cols-[minmax(0,1fr)_280px] gap-6 items-start">
        <motion.div
          className="min-w-0 space-y-6"
          key={mention.id}
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.15 }}
        >
          <OverviewTab mention={mention} onFeedback={onFeedback} onOpenPerson={() => setTab("person360")} notAFit={notAFit} />
          <div className="space-y-2">
            <Fold {...fold("person360")}>
              <Person360Tab mentionId={mention.id} platform={mention.platform} />
            </Fold>
            <Fold {...fold("thread")}>
              <ThreadTab mentionId={mention.id} />
            </Fold>
          </div>
        </motion.div>
        <SegmentFitPanel mention={mention} />
        <FundingPanel mention={mention} />
        <ResearchPanel mention={mention} />
      </div>
    </section>
  );
}
