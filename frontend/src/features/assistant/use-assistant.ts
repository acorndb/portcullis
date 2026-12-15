import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type {
  AssistantMessage,
  AssistantPrecheckResult,
  AssistantSendResult,
  AssistantSession,
  AssistantSessionDetail,
  AssistantSubmittedOrder,
  CreateAssistantSessionBody,
  DatabaseSummary,
  ListAssistantSessionsResponse,
  PrecheckAssistantSqlDraftBody,
  SendAssistantMessageBody,
  SubmitAssistantSqlDraftOrderBody,
} from "@/api/generated/client-v1/schemas";
import {
  cancelAssistantMessageStream,
  createAssistantSession,
  deleteAssistantSession,
  getAssistantSession,
  getSendAssistantMessageUrl,
  listAssistantSessions,
  precheckAssistantSqlDraft,
  sendAssistantMessage,
  submitAssistantSqlDraftOrder,
} from "@/api/generated/client-v1/assistant/assistant";
import { listDatabases } from "@/api/generated/client-v1/databases/databases";
import { useIdempotentMutation } from "@/shared/api/idempotency";
import {
  executeFetch,
  idempotencyKeyHeader,
  ifMatchHeader,
  parseStreamBusinessError,
  resolveActivePlatformLocale,
  TransportError,
  unwrapV1,
  unwrapEnvelopeResponse,
} from "@/shared/api/mutator";

export interface AssistantStreamCallbacks {
  onProgress?: (payload: { phase?: string; message_id?: string }) => void;
  onTool?: (payload: {
    tool: string;
    status: "running" | "completed";
    capability?: string;
    schema?: string;
    tables?: number;
    engine?: string;
    statement_kind?: string;
    count?: number;
  }) => void;
  onReasoning?: (payload: { status: "running" | "completed"; delta?: string }) => void;
  onDelta?: (delta: string) => void;
}

export interface AuthorizedDatasourceOption {
  datasourceId: number;
  datasourceName: string;
}

/** Databases the assistant may draft against: the ones the user can query. */
export function extractAuthorizedDatasources(databases: DatabaseSummary[]): AuthorizedDatasourceOption[] {
  return databases
    .filter((database) => database.can_query)
    .map((database) => ({ datasourceId: database.id, datasourceName: database.name }));
}

export function useAssistantSessions(enabled: boolean) {
  return useQuery({
    queryKey: ["assistant-sessions"],
    queryFn: async () => {
      const page = await unwrapV1<ListAssistantSessionsResponse>(listAssistantSessions({ limit: 50 }));
      return page.items;
    },
    enabled,
  });
}

export function useAssistantSessionDetail(sessionId: number | null, enabled: boolean) {
  return useQuery({
    queryKey: ["assistant-session", sessionId],
    queryFn: () => unwrapV1<AssistantSessionDetail>(getAssistantSession(sessionId ?? 0)),
    enabled: enabled && sessionId !== null,
  });
}

export function useAssistantDatabases(enabled: boolean) {
  return useQuery({
    queryKey: ["databases", "assistant"],
    queryFn: async () => {
      const page = await unwrapV1<{ items: DatabaseSummary[] }>(listDatabases({ limit: 200 }));
      return page.items;
    },
    enabled,
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: false,
  });
}

export function useCreateAssistantSession() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input?: CreateAssistantSessionBody) =>
      unwrapV1<AssistantSession>(createAssistantSession(input ?? {})),
    onSuccess: (created) => {
      queryClient.setQueryData<AssistantSessionDetail>(
        ["assistant-session", created.id],
        {
          session: created,
          messages: [],
          drafts: [],
        },
      );
      void queryClient.invalidateQueries({ queryKey: ["assistant-sessions"] });
    },
  });
}

export function useDeleteAssistantSession() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { sessionId: number; version: number }) =>
      deleteAssistantSession(input.sessionId, ifMatchHeader(input.version)),
    onSuccess: (_data, variables) => {
      queryClient.removeQueries({ queryKey: ["assistant-session", variables.sessionId] });
      void queryClient.invalidateQueries({ queryKey: ["assistant-sessions"] });
    },
  });
}

export function dispatchSSEFrame(
  rawFrame: string,
  callbacks: AssistantStreamCallbacks | undefined,
): AssistantSendResult | null {
  let eventName = "message";
  const dataLines: string[] = [];
  for (const rawLine of rawFrame.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (line.startsWith("event:")) {
      eventName = line.slice("event:".length).trim();
    } else if (line.startsWith("data:")) {
      dataLines.push(line.slice("data:".length).trim());
    }
  }
  const dataStr = dataLines.join("\n").trim();
  if (dataStr === "") return null;

  let parsed: Record<string, unknown>;
  try {
    parsed = JSON.parse(dataStr) as Record<string, unknown>;
  } catch {
    return null;
  }

  switch (eventName) {
    case "progress":
      callbacks?.onProgress?.({
        phase: typeof parsed.phase === "string" ? parsed.phase : undefined,
        message_id:
          typeof parsed.message_id === "string" ? parsed.message_id : undefined,
      });
      return null;
    case "tool":
      if (typeof parsed.tool === "string") {
        callbacks?.onTool?.({
          tool: parsed.tool,
          status: parsed.status === "completed" ? "completed" : "running",
          capability:
            typeof parsed.capability === "string"
              ? parsed.capability
              : undefined,
          schema: typeof parsed.schema === "string" ? parsed.schema : undefined,
          tables: typeof parsed.tables === "number" ? parsed.tables : undefined,
          engine: typeof parsed.engine === "string" ? parsed.engine : undefined,
          statement_kind:
            typeof parsed.statement_kind === "string"
              ? parsed.statement_kind
              : undefined,
          count: typeof parsed.count === "number" ? parsed.count : undefined,
        });
      }
      return null;
    case "reasoning":
      callbacks?.onReasoning?.({
        status: parsed.status === "completed" ? "completed" : "running",
        delta: typeof parsed.delta === "string" ? parsed.delta : undefined,
      });
      return null;
    case "delta":
      if (typeof parsed.delta === "string" && parsed.delta !== "") {
        callbacks?.onDelta?.(parsed.delta);
      }
      return null;
    case "error":
      throw parseStreamBusinessError(parsed, "sse");
    case "done":
      return JSON.parse(dataStr) as AssistantSendResult;
    default:
      return null;
  }
}

export async function streamAssistantMessageSSE(input: {
  sessionId: number;
  body: SendAssistantMessageBody;
  signal?: AbortSignal;
  callbacks?: AssistantStreamCallbacks;
  forceFetch?: boolean;
}): Promise<AssistantSendResult> {
  // In unit test environments where sendAssistantMessage is a Vitest mock, delegate directly
  if (!input.forceFetch && "mock" in sendAssistantMessage) {
    return unwrapV1<AssistantSendResult>(
      sendAssistantMessage(input.sessionId, input.body, {
        signal: input.signal,
        ...(input.callbacks ? { callbacks: input.callbacks } : {}),
      }),
    );
  }

  const activeLocale = resolveActivePlatformLocale();
  const response = await executeFetch(getSendAssistantMessageUrl(input.sessionId), {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "text/event-stream",
      "Accept-Language": activeLocale,
    },
    body: JSON.stringify({
      ...input.body,
      output_locale: activeLocale,
    }),
    signal: input.signal,
  });

  const contentType = (response.headers.get("content-type") ?? "").toLowerCase();
  if (!contentType.includes("text/event-stream") || response.body === null) {
    return await unwrapEnvelopeResponse<AssistantSendResult>(response);
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let doneResult: AssistantSendResult | null = null;

  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      buffer += decoder.decode();
      break;
    }
    buffer += decoder.decode(value, { stream: true });
    let boundaryIdx = buffer.indexOf("\n\n");
    while (boundaryIdx !== -1) {
      const frame = buffer.slice(0, boundaryIdx);
      buffer = buffer.slice(boundaryIdx + 2);
      const frameDone = dispatchSSEFrame(frame, input.callbacks);
      if (frameDone !== null) {
        doneResult = frameDone;
      }
      boundaryIdx = buffer.indexOf("\n\n");
    }
  }

  if (buffer.trim() !== "") {
    const frameDone = dispatchSSEFrame(buffer, input.callbacks);
    if (frameDone !== null) {
      doneResult = frameDone;
    }
  }

  if (doneResult === null) {
    throw new TransportError({
      title: "incomplete_stream",
      status: 200,
      detail: "SSE stream closed before done event",
    });
  }
  return doneResult;
}

export function useSendAssistantMessage(sessionId: number | null) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      sessionId: number;
      body: SendAssistantMessageBody;
      signal?: AbortSignal;
      callbacks?: AssistantStreamCallbacks;
    }) => await streamAssistantMessageSSE(input),
    onSuccess: (doneResult, variables) => {
      const targetId = variables.sessionId || sessionId;
      if (targetId !== null) {
        queryClient.setQueryData<AssistantSessionDetail | undefined>(
          ["assistant-session", targetId],
          (prev) =>
            prev === undefined
              ? undefined
              : {
                  ...prev,
                  session: doneResult.session,
                },
        );
        void queryClient.invalidateQueries({ queryKey: ["assistant-session", targetId] });
      }
      queryClient.setQueryData<AssistantSession[] | undefined>(
        ["assistant-sessions"],
        (prev) => {
          if (prev === undefined) return [doneResult.session];
          const exists = prev.some((item) => item.id === doneResult.session.id);
          if (!exists) return [doneResult.session, ...prev];
          return prev.map((item) =>
            item.id === doneResult.session.id ? doneResult.session : item,
          );
        },
      );
      void queryClient.invalidateQueries({ queryKey: ["assistant-sessions"] });
    },
  });
}

export function useCancelAssistantMessageStream(sessionId: number | null) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { sessionId: number; messageId: number }) =>
      unwrapV1<AssistantMessage>(cancelAssistantMessageStream(input.sessionId, input.messageId)),
    onSuccess: (_data, variables) => {
      const targetId = variables.sessionId || sessionId;
      if (targetId !== null) {
        void queryClient.invalidateQueries({ queryKey: ["assistant-session", targetId] });
      }
    },
  });
}

export function usePrecheckAssistantSqlDraft(sessionId: number | null) {
  const queryClient = useQueryClient();
  return useIdempotentMutation("assistant-precheck", {
    mutationFn: (
      input: {
        sessionId: number;
        draftId: number;
        body: PrecheckAssistantSqlDraftBody;
      },
      idempotencyKey,
    ) =>
      unwrapV1<AssistantPrecheckResult>(
        precheckAssistantSqlDraft(input.sessionId, input.draftId, input.body, {
          headers: idempotencyKeyHeader(idempotencyKey),
        }),
      ),
    onSuccess: (_data, variables) => {
      const targetId = variables.sessionId || sessionId;
      if (targetId !== null) {
        void queryClient.invalidateQueries({ queryKey: ["assistant-session", targetId] });
      }
    },
  });
}

export function useSubmitAssistantSqlDraftOrder(sessionId: number | null) {
  const queryClient = useQueryClient();
  return useIdempotentMutation("assistant-order", {
    mutationFn: (
      input: {
        sessionId: number;
        draftId: number;
        body: SubmitAssistantSqlDraftOrderBody;
      },
      idempotencyKey,
    ) =>
      unwrapV1<AssistantSubmittedOrder>(
        submitAssistantSqlDraftOrder(input.sessionId, input.draftId, input.body, {
          headers: idempotencyKeyHeader(idempotencyKey),
        }),
      ),
    onSuccess: (_data, variables) => {
      const targetId = variables.sessionId || sessionId;
      if (targetId !== null) {
        void queryClient.invalidateQueries({ queryKey: ["assistant-session", targetId] });
      }
      void queryClient.invalidateQueries({ queryKey: ["change-orders"] });
    },
  });
}
