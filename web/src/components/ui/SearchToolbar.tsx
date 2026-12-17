import dynamic from "next/dynamic";
import Search from "./Search";
import type { SearchState } from "@/hooks/useSearch";
import styles from "./SearchToolbar.module.css";

export type SearchFiltersProps = {
  state: SearchState;
  onChange: (changes: Partial<SearchState>) => void;
  expiryFilter?: boolean;
  sort?: boolean;
  dateRange?: { label: string }; // e.g. "Created", "Start date"
  trainingFilter?: boolean;
  staffFilter?: boolean;
};

type SearchToolbarProps = SearchFiltersProps & {
  id: string;
  placeholder: string;
};

const SearchFiltersClient = dynamic(() => import("./SearchFiltersClient"), {
  ssr: false,
});

// Search box with optional filters. Each filter is opted into with its prop
export default function SearchToolbar(props: SearchToolbarProps) {
  const { id, placeholder, ...filterProps } = props;
  const { state, onChange, expiryFilter, sort, dateRange, trainingFilter, staffFilter } = filterProps;
  const hasFilters = !!(expiryFilter || sort || dateRange || trainingFilter || staffFilter);

  return (
    <div className={styles.toolbar}>
      <Search
        id={id}
        placeholder={placeholder}
        defaultValue={state.query}
        onSearch={(query) => onChange({ query })}
        onClear={() => onChange({ query: "" })}
      />
      {hasFilters && <SearchFiltersClient {...filterProps} />}
    </div>
  );
}
