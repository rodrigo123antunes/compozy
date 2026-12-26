import type { ComputerId } from "@/lib/computer-scope";
import { queryOptions } from "@tanstack/react-query";

import { fetchSpeechStatus } from "../adapters/session-speech-api";
import { sessionKeysFor } from "./query-keys";

export const speechStatusOptions = (computerId: ComputerId) =>
  queryOptions({
    queryKey: sessionKeysFor(computerId).speechStatus(),
    queryFn: ({ signal }) => fetchSpeechStatus(signal, computerId),
    retry: false,
  });
