import { useQuery } from "@tanstack/react-query";
import { getHome } from "@/api/generated/client-v1/home/home";
import type { GetHomeResponse } from "@/api/generated/client-v1/schemas";
import { unwrapV1 } from "@/shared/api/mutator";

/** Home aggregation: pending-work counters plus the execution/grants/activity lists. */
export function useHomeQuery(enabled = true) {
  return useQuery({
    queryKey: ["home", "aggregate"],
    queryFn: () => unwrapV1<GetHomeResponse>(getHome()),
    enabled,
    staleTime: 60_000,
    refetchOnWindowFocus: false,
  });
}
