import { useEffect, useReducer, useRef, useState } from "react";
import { useRouter } from "next/router";
import type { ParsedUrlQuery } from "querystring";
import { ExpiryFilter, SortOrder, TrainingStatusFilter } from "@/openapi";
import { usePagination } from "./usePagination";

export type SearchState = {
  query: string;
  expiry?: ExpiryFilter;
  sort?: SortOrder;
  dateFrom?: string; // YYYY-MM-DD
  dateTo?: string; // YYYY-MM-DD
  training?: TrainingStatusFilter;
  approvedResearcher?: boolean;
  staff?: boolean;
};

// Thrown by a page's fetcher to show a specific error message
export class SearchError extends Error {}

const URL_KEYS = ["q", "expiry", "sort", "from", "to", "training", "approved_researcher", "staff"];
const EXPIRY_VALUES: ExpiryFilter[] = ["expired", "expiring"];
const SORT_VALUES: SortOrder[] = ["newest", "oldest"];
const TRAINING_VALUES: TrainingStatusFilter[] = ["valid", "expiring", "expired", "none"];
const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

function firstValue(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}

// Only accept known values so a hand-edited URL can't send an invalid request
function oneOf<T extends string>(value: string | undefined, allowed: T[]): T | undefined {
  return allowed.includes(value as T) ? (value as T) : undefined;
}

function dateValue(value: string | undefined): string | undefined {
  return value && DATE_PATTERN.test(value) ? value : undefined;
}

function booleanValue(value: string | undefined): boolean | undefined {
  if (value === "true") return true;
  if (value === "false") return false;
  return undefined;
}

function parseSearchState(urlQuery: ParsedUrlQuery): SearchState {
  return {
    query: firstValue(urlQuery.q) ?? "",
    expiry: oneOf(firstValue(urlQuery.expiry), EXPIRY_VALUES),
    sort: oneOf(firstValue(urlQuery.sort), SORT_VALUES),
    dateFrom: dateValue(firstValue(urlQuery.from)),
    dateTo: dateValue(firstValue(urlQuery.to)),
    training: oneOf(firstValue(urlQuery.training), TRAINING_VALUES),
    approvedResearcher: booleanValue(firstValue(urlQuery.approved_researcher)),
    staff: booleanValue(firstValue(urlQuery.staff)),
  };
}

function toUrlQuery(state: SearchState): Record<string, string> {
  const urlQuery: Record<string, string> = {};
  if (state.query) urlQuery.q = state.query;
  if (state.expiry) urlQuery.expiry = state.expiry;
  if (state.sort) urlQuery.sort = state.sort;
  if (state.dateFrom) urlQuery.from = state.dateFrom;
  if (state.dateTo) urlQuery.to = state.dateTo;
  if (state.training) urlQuery.training = state.training;
  if (state.approvedResearcher !== undefined) urlQuery.approved_researcher = String(state.approvedResearcher);
  if (state.staff !== undefined) urlQuery.staff = String(state.staff);
  return urlQuery;
}

type Fetcher<T> = (offset: number, state: SearchState) => Promise<T[]>;

// Search, filter and pagination state for a paginated search page. The search state lives in the URL
// so filtered views can be shared and survive navigating back to the page
export function useSearch<T>(fetcher: Fetcher<T>) {
  const router = useRouter();
  const state = parseSearchState(router.query);
  const stateKey = new URLSearchParams(toUrlQuery(state)).toString();

  const [items, setItems] = useState<T[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadToken, reload] = useReducer((x) => x + 1, 0);
  const latestLoad = useRef(0);

  const fetchPage = async (offset: number): Promise<T[] | undefined> => {
    setError(null);
    try {
      return await fetcher(offset, state);
    } catch (err) {
      console.error("Failed to fetch search results:", err);
      setError(err instanceof SearchError ? err.message : "Failed to fetch results. Please try again.");
      return undefined;
    }
  };

  const { offset, noMore, nextPage, previousPage, reset, pageSize } = usePagination<T>({
    fetchPage,
    onItemsFetched: setItems,
  });

  const loadFirstPage = async () => {
    const loadId = ++latestLoad.current;
    setIsLoading(true);
    reset();
    const firstPage = await fetchPage(0);
    if (loadId !== latestLoad.current) return; // a newer search has started
    if (firstPage !== undefined) setItems(firstPage);
    setIsLoading(false);
  };

  useEffect(() => {
    if (!router.isReady) return;
    // Each change to the search state starts a new request, resetting pagination and showing loading immediately.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    loadFirstPage();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [router.isReady, stateKey, reloadToken]);

  const setState = (changes: Partial<SearchState>) => {
    const otherParams = Object.fromEntries(Object.entries(router.query).filter(([key]) => !URL_KEYS.includes(key)));
    router.replace(
      { pathname: router.pathname, query: { ...otherParams, ...toUrlQuery({ ...state, ...changes }) } },
      undefined,
      { shallow: true }
    );
  };

  return {
    state,
    setState,
    items,
    isLoading,
    error,
    reload,
    pagination: { offset, noMore, nextPage, previousPage, pageSize },
  };
}
