import { useAuth } from "@/hooks/useAuth";
import { getUsers, UserData } from "@/openapi";
import Loading from "../ui/Loading";
import Box from "../ui/Box";
import Error from "../ui/Error";
import UsersList from "./UsersList";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import SearchToolbar from "../ui/SearchToolbar";
import { HelperText } from "../ui/uikitExports";
import { SearchError, SearchState, useSearch } from "@/hooks/useSearch";
import styles from "./Search.module.css";

const QUERY_PATTERN = /^\w[a-zA-Z0-9\-\.+@_\s]+\w$/;

function queryValidationError(query: string): string | null {
  if (query === "" || QUERY_PATTERN.test(query)) return null;
  return query.length < 3
    ? "Not enough characters; a minimum of 3 characters are required to perform search"
    : "Invalid query, only letters, numbers, spaces and the characters . + @ _ - are allowed";
}

// Users can only be searched by a query, which returns all matches in one response (no pagination)
const fetchUsers = async (_offset: number, state: SearchState): Promise<UserData[]> => {
  const query = state.query;
  if (query === "" || queryValidationError(query)) return [];

  const response = await getUsers({ query: { find: query } });
  if (responseIsError(response) || !response.data) {
    throw new SearchError(`Failed to search users: ${extractErrorMessage(response)}`);
  }
  return response.data;
};

export default function PeopleSearch() {
  const { authInProgress, isAuthed } = useAuth();
  const { state, setState, items: users, isLoading, error } = useSearch(fetchUsers);

  if (authInProgress || !isAuthed) return null;

  const searchTerm = state.query;
  const validationError = queryValidationError(searchTerm);

  return (
    <>
      <div className={styles["search-wrapper"]}>
        <SearchToolbar id="user-search" placeholder="Search users..." state={state} onChange={setState} />
        <HelperText>
          <small>Search by user&apos;s name, email address or user principal</small>
        </HelperText>
      </div>
      {validationError && <Error message={validationError} />}
      {error && <Error message={error} />}
      {isLoading && searchTerm.length > 0 && !validationError && <Loading />}

      {!isLoading &&
        !error &&
        !validationError &&
        searchTerm.length > 0 &&
        (users.length === 0 ? (
          <Box>
            <div className={styles["no-users-found"]}>
              No users found for &ldquo;{searchTerm}&rdquo;. Try another query
            </div>
          </Box>
        ) : (
          <>
            <h3 className={styles["results-heading"]}>Results for &ldquo;{searchTerm}&rdquo;</h3>
            <UsersList users={users} />
          </>
        ))}
    </>
  );
}
