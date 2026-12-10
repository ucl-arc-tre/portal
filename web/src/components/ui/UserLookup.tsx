import { ReactElement, useEffect, useState } from "react";
import { Alert, AlertMessage, CheckSquareIcon, HelperText, Input, Label } from "./uikitExports";
import Button from "./Button";
import { getUsersLookup, postUsersInvite, UserDataLookup } from "@/openapi";
import styles from "./UserLookup.module.css";
import Loading from "./Loading";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";

const selectedUserCache = new Map<string, Promise<UserDataLookup | null>>();
const searchResultsCache = new Map<string, Promise<UserDataLookup[]>>();

const normaliseSearchQuery = (query: string) => query.trim().toLowerCase();

const fetchExactUser = (username: string) => {
  const cached = selectedUserCache.get(username);
  if (cached) return cached;

  const request = getUsersLookup({
    query: {
      find: username,
    },
  })
    .then((response) => response?.data?.find((user) => user.username === username) ?? null)
    .catch((error) => {
      selectedUserCache.delete(username);
      throw error;
    });

  selectedUserCache.set(username, request);
  return request;
};

const fetchSearchResults = (query: string) => {
  const cacheKey = normaliseSearchQuery(query);
  const cached = searchResultsCache.get(cacheKey);
  if (cached) return cached;

  const request = getUsersLookup({ query: { find: query } })
    .then((response) => {
      if (responseIsError(response)) {
        throw new Error(extractErrorMessage(response));
      }

      return response?.data || [];
    })
    .catch((error) => {
      searchResultsCache.delete(cacheKey);
      throw error;
    });

  searchResultsCache.set(cacheKey, request);
  return request;
};

type UserLookupProps = {
  filterByApprovedResearchers: boolean;
  usernames: string[];
  appendUsername: (value: string) => void;
  removeUsername: (username: string) => void;
  roleControl?: ReactElement | ((user: UserDataLookup) => ReactElement | null);
  studyName?: string;
  projectName?: string;
  limit?: number;
  filterExcludeUsername?: string;
};
export default function UserLookup(props: UserLookupProps) {
  const {
    filterByApprovedResearchers,
    usernames,
    appendUsername,
    removeUsername,
    roleControl,
    studyName,
    projectName,
    limit = 100,
    filterExcludeUsername: filterExcludeUsername,
  } = props;
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<UserDataLookup[]>([]);
  const [searchErrorMessage, setSearchErrorMessage] = useState("");
  const [isLoading, setIsLoading] = useState(false);
  const [noResultsFound, setNoResultsFound] = useState(false);
  const [selectedUsers, setSelectedUsers] = useState<UserDataLookup[]>([]);
  const [inviteLoading, setInviteLoading] = useState(false);
  const [successMessage, setSuccessMessage] = useState("");
  const [inviteErrorMessage, setInviteErrorMessage] = useState("");
  const usernamesKey = usernames.join("\0");

  const regex = /^\w[a-zA-Z0-9\-\.+@_\s]+\w$/;

  useEffect(() => {
    let isActive = true;

    const fetchSelectedUsers = async () => {
      const selectedUsernames = usernamesKey ? usernamesKey.split("\0") : [];

      if (selectedUsernames.length === 0) {
        setSelectedUsers([]);
        setNoResultsFound(false);
        return;
      }

      setIsLoading(true);

      try {
        const fetchedUsers = await Promise.all(selectedUsernames.map(fetchExactUser));
        if (isActive) {
          setSelectedUsers(fetchedUsers.filter((user): user is UserDataLookup => user !== null));
        }
      } catch (error) {
        console.error("Failed to fetch selected users from usernames:", error);
      } finally {
        if (isActive) {
          setIsLoading(false);
        }
      }
    };
    fetchSelectedUsers();

    return () => {
      isActive = false;
    };
  }, [usernamesKey]);

  const handleSearch = async (query: string) => {
    setSearchErrorMessage("");
    setInviteErrorMessage("");

    const isValid = new RegExp(regex).test(query);

    if (!isValid) {
      setSearchErrorMessage(
        "Invalid query, only letters, numbers, spaces and the characters . + @ _ - are allowed, and it must start and end with a letter or number."
      );
      return;
    }

    setIsLoading(true);
    try {
      const results = await fetchSearchResults(query);
      let filteredResults = results;

      if (filterByApprovedResearchers) {
        filteredResults = filteredResults.filter((result) => result.is_valid_approved_researcher);
      }

      if (usernames.length > 0) {
        filteredResults = filteredResults.filter((result) => !usernames.some((u) => u === result.username));
      }

      setSearchResults(filteredResults);
      setNoResultsFound(filteredResults.length === 0);
    } catch (error) {
      console.error("Failed to search users:", error);
      if (error instanceof Error) {
        setSearchErrorMessage(error.message);
      }
      setNoResultsFound(false);
    } finally {
      setIsLoading(false);
    }
  };

  const handleAddUser = (user: UserDataLookup) => {
    if (!selectedUsers.some((u) => u.username === user.username)) {
      setSelectedUsers([...selectedUsers, user]);
      // hiding with CSS rather than removing from list so it shows up again if removed from selected users
      document
        .getElementById("search-results")
        ?.querySelector(`[data-id="${user.username}"]`)
        ?.classList.add(styles.hidden);
    }
    if (!usernames.some((u) => u === user.username)) {
      appendUsername(user.username);
    }
  };

  const handleRemoveUser = (user: UserDataLookup) => {
    setSelectedUsers(selectedUsers.filter((u) => u.username !== user.username));
    document
      .getElementById("search-results")
      ?.querySelector(`[data-id="${user.username}"]`)
      ?.classList.remove(styles.hidden);
    const index = usernames.findIndex((u) => u === user.username);
    if (index !== -1) {
      removeUsername(user.username);
    }
  };

  const handleSendInvite = async (email: string) => {
    setInviteErrorMessage("");
    setInviteLoading(true);
    const isValid = new RegExp(regex).test(email);
    if (!isValid) {
      setInviteErrorMessage("Invalid entry, only letters, numbers, spaces and the characters . + @ _ - are allowed");
      return;
    }
    try {
      const response = await postUsersInvite({
        body: { email: email, study_name: studyName, project_name: projectName },
      });
      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setInviteErrorMessage(errorMsg);
        return;
      }
      setInviteErrorMessage("");
      setSuccessMessage("Invite sent");
      setSearchQuery("");
    } catch (err) {
      console.error("Invite post error:", err);
      setInviteErrorMessage("Failed to send invitation. Please try again.");
    } finally {
      setInviteLoading(false);
    }
  };

  return (
    <>
      <div className={styles.lookup}>
        <Input
          type="text"
          placeholder={filterByApprovedResearchers ? "Search approved researchers..." : "Search users..."}
          data-cy="user-lookup"
          id="lookup"
          onChange={(e) => {
            setSearchQuery(e.target.value);
            if (e.target.value.length < 3) {
              setSearchResults([]);
              setSearchErrorMessage("");
              setNoResultsFound(false);
            }
          }}
          value={searchQuery}
        />
        <Button
          onClick={() => handleSearch(searchQuery)}
          disabled={isLoading || searchQuery.length < 3}
          data-cy="user-lookup-submit"
        >
          Search
        </Button>
      </div>
      {isLoading && (
        <span className={styles.loader}>
          <Loading message="searching users" size="small" />
        </span>
      )}
      {searchQuery.length >= 3 &&
        (noResultsFound ? (
          <Alert type="warning">
            {filterByApprovedResearchers ? "No approved researchers" : "No users"}
            {` found matching '${searchQuery}' `}
            {searchQuery.includes("@") && (
              <Button
                size="small"
                variant="secondary"
                onClick={() => handleSendInvite(searchQuery)}
                disabled={inviteLoading && !inviteErrorMessage}
                loading={inviteLoading && !inviteErrorMessage}
                data-cy="invite-user"
              >
                Invite
              </Button>
            )}
            <AlertMessage>
              {searchQuery.includes("@") && !searchQuery.includes(process.env.NEXT_PUBLIC_DOMAIN_NAME!) && (
                <HelperText>
                  This user appears to be external to UCL. You will need to upload a contract to the relevant Studies
                  for any external researchers you invite.
                </HelperText>
              )}
            </AlertMessage>
          </Alert>
        ) : searchResults.length > 0 ? (
          <div id="search-results">
            {searchResults.map((result) => {
              const isExcludedOwner = result.username === filterExcludeUsername;
              return (
                <div
                  className={`${styles["user-item"]} ${isExcludedOwner ? styles.disabled : styles.result}`}
                  key={result.username}
                  data-id={result.username}
                >
                  <div className={styles["user-info"]}>
                    <div>
                      <h4>{result.chosen_name ? result.chosen_name : result.username}</h4>
                      <p>{result.chosen_name && result.username}</p>
                    </div>
                  </div>
                  {isExcludedOwner ? (
                    <HelperText>Study owners can&apos;t also be an admin on the same study</HelperText>
                  ) : (
                    selectedUsers.length < limit && (
                      <Button
                        size="small"
                        variant="secondary"
                        onClick={() => handleAddUser(result)}
                        data-cy="add-user-to-selection"
                      >
                        + Add
                      </Button>
                    )
                  )}
                </div>
              );
            })}
          </div>
        ) : null)}

      {selectedUsers.length === 0 ? (
        <HelperText>No users selected</HelperText>
      ) : (
        <div className={styles["selected-users"]}>
          <Label>Selected Users</Label>
          {selectedUsers.map((result) => (
            <div className={`${styles["user-item"]} ${styles.selected}`} key={result.username}>
              <div className={styles["user-info"]}>
                <CheckSquareIcon />
                <div>
                  <h4>{result.chosen_name}</h4>
                  <p>{result.username}</p>
                </div>
              </div>
              <Button
                size="small"
                variant="secondary-destructive"
                onClick={() => handleRemoveUser(result)}
                data-cy="remove-user-from-selection"
              >
                x Remove
              </Button>
              {roleControl && (
                <div className={styles["role-control"]}>
                  <h5 className={styles["role-heading"]}>Roles</h5>
                  {typeof roleControl === "function" ? roleControl(result) : roleControl}
                </div>
              )}
            </div>
          ))}
        </div>
      )}

      {(searchErrorMessage || successMessage || inviteErrorMessage) && (
        <Alert type={successMessage ? "success" : "error"}>
          <AlertMessage>{searchErrorMessage || successMessage || inviteErrorMessage}</AlertMessage>
        </Alert>
      )}
    </>
  );
}
