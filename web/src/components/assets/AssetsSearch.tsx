import { useState } from "react";
import { Asset, getAssets } from "@/openapi";
import PageHeader from "@/components/ui/PageHeader";
import { HelperText } from "@/components/ui/uikitExports";
import SearchToolbar from "@/components/ui/SearchToolbar";
import { AssetDefinition } from "@/components/shared/entityDefinitions";
import Loading from "@/components/ui/Loading";
import Error from "@/components/ui/Error";
import NoObjects from "@/components/ui/NoObjects";
import Pagination from "@/components/ui/Pagination";
import AssetResultsList from "./AssetResultsList";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import { DEFAULT_PAGE_SIZE } from "@/hooks/usePagination";
import { SearchError, SearchState, useSearch } from "@/hooks/useSearch";
import styles from "./AssetsSearch.module.css";
import { useAuth } from "@/hooks/useAuth";

const fetchAssets = async (offset: number, state: SearchState): Promise<Asset[]> => {
  const response = await getAssets({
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
    throw new SearchError(`Failed to fetch assets: ${extractErrorMessage(response)}`);
  }
  return response.data;
};

export default function AssetsSearch() {
  const { canSeeAllStudies } = useAuth();
  const [infoCalloutExpanded, setInfoCalloutExpanded] = useState(false);
  const { state, setState, items: assets, isLoading, error, pagination } = useSearch(fetchAssets);

  if (error) {
    return <Error message={error} />;
  }

  return (
    <div className={styles.container}>
      <PageHeader
        title={canSeeAllStudies ? "All Assets" : "Your Assets"}
        info={{
          label: "Toggle asset definition",
          expanded: infoCalloutExpanded,
          onToggle: () => setInfoCalloutExpanded(!infoCalloutExpanded),
        }}
      />

      {infoCalloutExpanded && <AssetDefinition />}

      <HelperText>Search assets you have access to across all studies.</HelperText>
      <SearchToolbar
        id="assets-search"
        placeholder="Search Assets"
        state={state}
        onChange={setState}
        expiryFilter
        dateRange={{ label: "Created" }}
        sort
      />

      <div className={styles.results}>
        {isLoading && <Loading message="Loading assets..." />}

        {!isLoading && assets.length === 0 && <NoObjects message="No assets found" />}

        {!isLoading && assets.length > 0 && (
          <>
            <AssetResultsList assets={assets} />
            <Pagination
              offset={pagination.offset}
              pageSize={pagination.pageSize}
              itemCount={assets.length}
              noMore={pagination.noMore}
              itemLabel="assets"
              onNext={pagination.nextPage}
              onPrevious={pagination.previousPage}
            />
          </>
        )}
      </div>
    </div>
  );
}
