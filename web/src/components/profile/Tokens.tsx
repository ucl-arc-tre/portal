import { useEffect, useState } from "react";
import Box from "../ui/Box";
import Dialog from "../ui/Dialog";
import Button from "../ui/Button";
import TextLink from "../ui/TextLink";
import { useForm } from "react-hook-form";
import {
  deleteTokensByEnvironmentByTokenId,
  postTokensByEnvironment,
  getTokensByEnvironment,
  Token,
  TokenAccess,
} from "@/openapi";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import styles from "./Tokens.module.css";
import { Alert, AlertMessage, HelperText, Label } from "../ui/uikitExports";
import Error from "../ui/Error";

type Props = {
  environment: "tre" | "dsh";
};

const environmentTitles: Record<Props["environment"], string> = {
  tre: "TRE",
  dsh: "DSH",
};

const environmentAPISpecs: Record<Props["environment"], string> = {
  tre: "tre.yaml",
  dsh: "dsh.yaml",
};

const environmentExamples: Record<Props["environment"], string> = {
  tre: `curl -H "Authorization: Bearer <token>" \ https://portal.arc.ucl.ac.uk/tre/api/v0/user-status?username=bob`,
  dsh: `curl -H "Authorization: Bearer <token>" \ https://portal.arc.ucl.ac.uk/dsh/api/v0/approved-researchers`,
};

const accessLabels: Record<TokenAccess, string> = {
  full: "Full",
  sensitiveredcap: "REDCap access list only",
};

const redcapAccessExample = `curl -H "Authorization: Bearer <token>" \ https://portal.arc.ucl.ac.uk/tre/api/v0/sensitiveredcap/access`;

type FormData = {
  name: string;
  expiryDays: string;
  access: TokenAccess;
};

export default function Tokens(props: Props) {
  const [formOpen, setFormOpen] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [formErrorMessage, setFormErrorMessage] = useState<string | null>(null);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [tokens, setTokens] = useState<Array<Token>>([]);
  const [tokenValue, setTokenValue] = useState<string | null>(null);
  const [tokenAccess, setTokenAccess] = useState<TokenAccess>("full");

  const { environment } = props;
  const environmentTitle = environmentTitles[environment];

  useEffect(() => {
    const fetchTokens = async () => {
      try {
        const response = await getTokensByEnvironment({ path: { environment } });
        if (responseIsError(response) || !response.data) {
          const errorMsg = extractErrorMessage(response);
          setErrorMessage(`Failed to load tokens: ${errorMsg}`);
          return;
        }
        setTokens(response.data);
      } catch {
        setErrorMessage("Failed to load tokens. Please try again later.");
      }
    };
    fetchTokens();
  }, [environment, setTokens]);

  const handleCloseForm = () => {
    setFormOpen(false);
    setTokenValue(null);
    reset();
  };

  const handleCreateClick = () => {
    setFormOpen(true);
  };

  const handleDelete = async (id: string) => {
    const userConfirmed = window.confirm("Are you sure you want to revoke this token?");
    if (!userConfirmed) {
      return;
    }

    setErrorMessage(null);
    const response = await deleteTokensByEnvironmentByTokenId({
      path: { environment, tokenId: id },
    });
    if (responseIsError(response)) {
      const errorMsg = extractErrorMessage(response);
      setErrorMessage(`Failed to delete token: ${errorMsg}`);
      return;
    }
    setTokens(tokens.filter((token) => token.id !== id));
  };

  const onFormSubmit = async (data: FormData) => {
    try {
      setIsSubmitting(true);
      setFormErrorMessage(null);

      const response = await postTokensByEnvironment({
        path: { environment },
        body: {
          name: data.name,
          valid_for_days: parseInt(data.expiryDays),
          access: data.access,
        },
      });
      if (responseIsError(response) || !response.data) {
        const errorMsg = extractErrorMessage(response);
        setFormErrorMessage(errorMsg);
        return;
      }

      setTokenValue(response.data.value);
      setTokenAccess(response.data.access);
      const newToken: Token = {
        id: response.data.id,
        name: data.name,
        expires_at: response.data.expires_at,
        access: response.data.access,
      };
      setTokens([...tokens, newToken]);
    } catch (error) {
      console.error("Error creating token:", error);
      setFormErrorMessage("Error: " + String((error as Error).message));
    } finally {
      setIsSubmitting(false);
    }
  };

  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<FormData>({
    defaultValues: {
      name: "",
      access: "full",
    },
  });

  return (
    <div data-cy={`tokens-${environment}`}>
      <Box>
        <div className={styles["title-container"]}>
          <h3>{environmentTitle} API Tokens</h3>
          <Button onClick={handleCreateClick} data-cy="create-token-button">
            Create
          </Button>
        </div>

        {tokens.length == 0 && !tokenValue && (
          <div className={styles.list}>
            <p>No items to display</p>
            <HelperText>
              <TextLink
                href={`https://github.com/ucl-arc-tre/portal/blob/main/api/${environmentAPISpecs[environment]}`}
              >
                {environmentTitle} API
              </TextLink>{" "}
              tokens can be used to query the state of approved researchers and studies from the portal.
            </HelperText>
          </div>
        )}

        {tokens.length > 0 && (
          <div>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Expiry</th>
                  {environment === "tre" && <th>Access</th>}
                  <th>Action</th>
                </tr>
              </thead>
              <tbody className={styles.tbody}>
                {tokens.map((token) => (
                  <tr key={token.id} className={styles.row}>
                    <td>{token.name}</td>
                    <td>{token.expires_at}</td>
                    {environment === "tre" && <td>{accessLabels[token.access]}</td>}
                    <td>
                      <Button
                        onClick={() => handleDelete(token.id)}
                        aria-label={`Delete ${token.name}`}
                        variant="primary-destructive"
                        size="small"
                      >
                        Delete
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {errorMessage && <Error message={errorMessage} />}
      </Box>

      {formOpen && (
        <Dialog setDialogOpen={handleCloseForm} cy="create-token-form">
          {!tokenValue && (
            <form onSubmit={handleSubmit(onFormSubmit)} className="form">
              <h3>{environmentTitle} API Tokens</h3>
              <div className={styles.field}>
                <Label htmlFor="name">Name *</Label>
                <input
                  id="name"
                  type="text"
                  {...register("name", {
                    required: "Name is required",
                    minLength: { value: 1, message: "Name must be at least 1 characters" },
                    maxLength: { value: 50, message: "Name must be less than 50 characters" },
                  })}
                  aria-invalid={!!errors.name}
                  className={errors.name ? styles.error : ""}
                />
                {errors.name && <Error message={errors.name.message} />}
              </div>

              <div className={styles.field}>
                <Label htmlFor="expiryDays">Expires after *</Label>
                <select {...register("expiryDays")}>
                  <option value="7">7 Days</option>
                  <option value="30">1 Month</option>
                  <option value="90">3 Months</option>
                  <option value="180">6 Months</option>
                  <option value="365">1 Year</option>
                </select>
              </div>

              {environment === "tre" && (
                <div className={styles.field}>
                  <Label htmlFor="access">Access *</Label>
                  <select id="access" {...register("access")}>
                    <option value="full">Full TRE API</option>
                    <option value="sensitiveredcap">REDCap access list only</option>
                  </select>
                  <HelperText>
                    REDCap access tokens can only read the REDCap access list, e.g. for the REDCap proxy.
                  </HelperText>
                </div>
              )}

              {formErrorMessage && <Error message={formErrorMessage} />}

              <div className={styles.actions}>
                <Button type="submit" disabled={isSubmitting} className={styles["submit-button"]}>
                  {isSubmitting ? "Creating..." : "Create"}
                </Button>
              </div>
            </form>
          )}

          {tokenValue && (
            <div className={styles["token-container"]}>
              <Alert type="info">
                Use this bearer token for the{" "}
                <TextLink
                  href={`https://github.com/ucl-arc-tre/portal/blob/main/api/${environmentAPISpecs[environment]}`}
                >
                  {environmentTitle} API
                </TextLink>{" "}
                with e.g.
                <p className={styles.code}>
                  {tokenAccess === "sensitiveredcap" ? redcapAccessExample : environmentExamples[environment]}
                </p>
              </Alert>
              <div className={styles["token-display"]} data-cy="token-value">
                {tokenValue}
              </div>
              <Alert type="warning">
                <AlertMessage>Save this token securely now. It will not be shown again</AlertMessage>
              </Alert>
            </div>
          )}
        </Dialog>
      )}
    </div>
  );
}
