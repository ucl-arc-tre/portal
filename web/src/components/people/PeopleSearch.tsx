import { useAuth } from "@/hooks/useAuth";
import { getUsers, UserData } from "@/openapi";
import Loading from "../ui/Loading";
import Error from "../ui/Error";
import NoObjects from "../ui/NoObjects";
import Pagination from "../ui/Pagination";
import UsersList from "./UsersList";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import SearchToolbar from "../ui/SearchToolbar";
import { HelperText } from "../ui/uikitExports";
import { DEFAULT_PAGE_SIZE } from "@/hooks/usePagination";
import { SearchError, SearchState, useSearch } from "@/hooks/useSearch";
import styles from "./PeopleSearch.module.css";

const QUERY_PATTERN = /^\w[a-zA-Z0-9\-\.+@_\s]+\w$/;

function queryValidationError(query: string): string | null {
  if (query === "" || QUERY_PATTERN.test(query)) return null;
  return query.length < 3
    ? "Not enough characters; a minimum of 3 characters are required to perform search"
    : "Invalid query, only letters, numbers, spaces and the characters . + @ _ - are allowed";
}

const fetchUsers = async (offset: number, state: SearchState): Promise<UserData[]> => {
  if (queryValidationError(state.query)) return [];

  const response = await getUsers({
    query: {
      offset,
      limit: DEFAULT_PAGE_SIZE,
      find: state.query || undefined,
      training: state.training,
      approved_researcher: state.approvedResearcher,
      staff: state.staff,
    },
  });
  if (responseIsError(response) || !response.data) {
    throw new SearchError(`Failed to search users: ${extractErrorMessage(response)}`);
  }
  return response.data;
};

export default function PeopleSearch() {
  const { authInProgress, isAuthed } = useAuth();
  const { state, setState, items: users, isLoading, error, pagination } = useSearch(fetchUsers);

  if (authInProgress || !isAuthed) return null;

  const validationError = queryValidationError(state.query);

  return (
    <>
      <div className={styles["search-wrapper"]}>
        <SearchToolbar
          id="user-search"
          placeholder="Search users..."
          state={state}
          onChange={setState}
          trainingFilter
          approvedResearcherFilter
          staffFilter
        />
        <HelperText>
          <small>Search by user&apos;s name, email address or user principal</small>
        </HelperText>
      </div>
      {validationError && <Error message={validationError} />}
      {error && <Error message={error} />}
      {isLoading && !validationError && <Loading message="Loading users..." />}

      {!isLoading && !error && !validationError && users.length === 0 && <NoObjects message="No users found" />}

      {!isLoading && !error && !validationError && users.length > 0 && (
        <>
          <UsersList users={users} />
          <Pagination
            offset={pagination.offset}
            pageSize={pagination.pageSize}
            itemCount={users.length}
            noMore={pagination.noMore}
            itemLabel="users"
            onNext={pagination.nextPage}
            onPrevious={pagination.previousPage}
          />
        </>
      )}
    </>
  );
}
