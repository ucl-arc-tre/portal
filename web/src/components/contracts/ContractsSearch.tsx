import { useState } from "react";
import { HelperText } from "@/components/ui/uikitExports";
import SearchToolbar from "@/components/ui/SearchToolbar";
import styles from "./ContractsSearch.module.css";
import PageHeader from "../ui/PageHeader";
import { useAuth } from "@/hooks/useAuth";
import { ContractDefinition } from "../shared/entityDefinitions";
import { Contract, getContracts } from "@/openapi";
import { DEFAULT_PAGE_SIZE } from "@/hooks/usePagination";
import { SearchError, SearchState, useSearch } from "@/hooks/useSearch";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import Error from "../ui/Error";
import Loading from "../ui/Loading";
import NoObjects from "../ui/NoObjects";
import Pagination from "../ui/Pagination";
import ContractResultsList from "./ContractResultsList";

const fetchContracts = async (offset: number, state: SearchState): Promise<Contract[]> => {
  const response = await getContracts({
    query: {
      offset,
      limit: DEFAULT_PAGE_SIZE,
      query: state.query || undefined,
      expiry: state.expiry,
      sort: state.sort,
      date_from: state.dateFrom,
      date_to: state.dateTo,
    },
  });
  if (responseIsError(response) || !response.data) {
    throw new SearchError(`Failed to fetch contracts: ${extractErrorMessage(response)}`);
  }
  return response.data;
};

export default function ContractsSearch() {
  const [infoCalloutExpanded, setInfoCalloutExpanded] = useState(false);
  const { canSeeAllStudies } = useAuth();
  const { state, setState, items: contracts, isLoading, error, pagination } = useSearch(fetchContracts);

  if (error) {
    return <Error message={error} />;
  }

  return (
    <div className={styles.container}>
      <PageHeader
        title={canSeeAllStudies ? "All Contracts" : "Your Contracts"}
        info={{
          label: "Toggle contract definition",
          expanded: infoCalloutExpanded,
          onToggle: () => setInfoCalloutExpanded(!infoCalloutExpanded),
        }}
      />

      {infoCalloutExpanded && <ContractDefinition />}

      <HelperText>Search contracts you have access to across all studies.</HelperText>
      <SearchToolbar
        id="contracts-search"
        placeholder="Search contracts by name or third party"
        state={state}
        onChange={setState}
        expiryFilter
        dateRange={{ label: "Start date" }}
        sort
      />

      <div className={styles.results}>
        {isLoading && <Loading message="Loading contracts..." />}

        {!isLoading && contracts.length === 0 && <NoObjects message="No contracts found" />}

        {!isLoading && contracts.length > 0 && (
          <>
            <ContractResultsList contracts={contracts} />
            <Pagination
              offset={pagination.offset}
              pageSize={pagination.pageSize}
              itemCount={contracts.length}
              noMore={pagination.noMore}
              itemLabel="contracts"
              onNext={pagination.nextPage}
              onPrevious={pagination.previousPage}
            />
          </>
        )}
      </div>
    </div>
  );
}
