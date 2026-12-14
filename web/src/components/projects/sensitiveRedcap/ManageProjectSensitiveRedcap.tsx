import { useEffect, useState } from "react";
import Link from "next/link";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import { useAuth } from "@/hooks/useAuth";
import { useRouter } from "next/router";
import {
  EnvironmentName,
  ProjectSensitiveRedcap,
  Study,
  getProjectsTreByProjectId,
  getProjectsDshByProjectId,
  postProjectsSensitiveredcapByProjectIdCreate,
} from "@/openapi";
import Title from "@/components/ui/Title";
import LoginFallback from "@/components/ui/LoginFallback";
import Loading from "@/components/ui/Loading";
import Box from "@/components/ui/Box";
import Error from "@/components/ui/Error";
import DetailsField from "@/components/ui/DetailsField";
import TabCollection from "@/components/ui/TabCollection";
import AssetCard from "@/components/assets/AssetCard";
import Button from "@/components/ui/Button";
import PageHeader from "@/components/ui/PageHeader";
import StatusBadge from "@/components/ui/StatusBadge";
import Dialog from "@/components/ui/Dialog";
import { Alert, AlertMessage } from "@/components/ui/uikitExports";
import ProjectForm from "@/components/projects/ProjectForm";
import styles from "./ManageProjectSensitiveRedcap.module.css";

type Props = {
  project: ProjectSensitiveRedcap;
  fetchData: () => void;
};

function LinkedProjects({
  ids,
  environment,
}: {
  ids: string[];
  environment: "ARC Trusted Research Environment" | "Data Safe Haven";
}) {
  const [results, setResults] = useState<Record<string, string | null>>({});

  useEffect(() => {
    let cancelled = false;
    const lookup = environment === "Data Safe Haven" ? getProjectsDshByProjectId : getProjectsTreByProjectId;
    const loadProjects = async () => {
      const entries = await Promise.all(
        [...new Set(ids)].map(async (id): Promise<[string, string | null]> => {
          try {
            const response = await lookup({ path: { projectId: id } });
            return [id, responseIsError(response) || !response.data ? null : response.data.name];
          } catch {
            return [id, null];
          }
        })
      );
      if (!cancelled) setResults(Object.fromEntries(entries));
    };
    void loadProjects();
    return () => {
      cancelled = true;
    };
  }, [ids, environment]);

  if (ids.length === 0) return <>None</>;

  return (
    <ul className={styles.linkedProjects}>
      {[...new Set(ids)].map((id) => (
        <li key={id}>
          {results[id] === undefined ? (
            "Loading project…"
          ) : results[id] === null ? (
            "Project unavailable or access denied"
          ) : (
            <Link href={{ pathname: "/projects/manage", query: { projectId: id, environment } }}>{results[id]}</Link>
          )}
        </li>
      ))}
    </ul>
  );
}

export default function ManageProjectSensitiveRedcap({ project, fetchData }: Props) {
  const { authInProgress, isAuthed, isProjectOwner } = useAuth();
  const [showEditForm, setShowEditForm] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showCreateConfirm, setShowCreateConfirm] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const canEdit = isProjectOwner(project.id);
  const editingEnabled = project.status === "incomplete" || project.status === "deployed";
  const canCreateInRedcap = canEdit && project.status === "incomplete";
  const previousAttemptFailed = canCreateInRedcap && project.last_creation_failed;
  const approvedStudies = [{ id: project.study_id, title: project.study_title } as Study];
  const router = useRouter();
  const tab = router.query.tab === "assets" ? "assets" : "project";

  const handleCreateInRedcap = async () => {
    setIsCreating(true);
    setError(null);

    try {
      const response = await postProjectsSensitiveredcapByProjectIdCreate({ path: { projectId: project.id } });
      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setError(`Failed to deploy REDCap project: ${errorMsg}`);
        return;
      }
      fetchData();
    } catch (err) {
      console.error("Failed to deploy project in REDCap:", err);
      setError("Failed to deploy project in REDCap. Please try again.");
    } finally {
      setIsCreating(false);
      setShowCreateConfirm(false);
    }
  };

  if (authInProgress) return <Loading />;
  if (!isAuthed) return <LoginFallback />;

  if (error) {
    return (
      <div>
        <Title text="Error" />
        <Error message={error} />
        <Button onClick={() => router.push("/projects")} variant="secondary">
          Back to Projects
        </Button>
      </div>
    );
  }

  return (
    <>
      <PageHeader title={project.name}>
        {canEdit && (
          <div className={styles.buttons}>
            {editingEnabled && (
              <Button onClick={() => setShowEditForm(true)} size="small" variant="secondary" disabled={isCreating}>
                Edit Project
              </Button>
            )}
            {canCreateInRedcap && (
              <Button
                onClick={() => setShowCreateConfirm(true)}
                size="small"
                disabled={isCreating}
                cy="create-redcap-project-button"
              >
                {isCreating ? "Deploying in REDCap..." : "Deploy REDCap Project"}
              </Button>
            )}
          </div>
        )}
      </PageHeader>
      {showEditForm && canEdit && (
        <ProjectForm
          approvedStudies={approvedStudies}
          editingProject={project}
          handleCancelCreate={() => setShowEditForm(false)}
          handleProjectCreated={() => {
            setShowEditForm(false);
            fetchData();
          }}
        />
      )}
      <TabCollection
        tabs={[
          { name: "project", label: "Project Overview" },
          { name: "assets", count: project.assets?.length ?? 0 },
        ]}
        defaultTab={tab}
      />
      {tab === "project" && (
        <Box>
          {canCreateInRedcap && !previousAttemptFailed && (
            <Alert type="info" className={styles.alert}>
              <AlertMessage>
                Please review your project details below. Once you are satisfied, deploy the project in REDCap. The
                linked TRE Projects and DSH Projects within the same Study will then be given access to it.
              </AlertMessage>
            </Alert>
          )}
          {canCreateInRedcap && previousAttemptFailed && (
            <Alert type="warning" className={styles.alert}>
              <AlertMessage>
                <span data-cy="redcap-create-warning">
                  A previous attempt to deploy this project in REDCap failed. Please review the details below and try
                  again.
                </span>
              </AlertMessage>
            </Alert>
          )}
          {project.status === "creating" && (
            <Alert type="info" className={styles.alert}>
              <AlertMessage>This project is being deployed in REDCap.</AlertMessage>
            </Alert>
          )}
          <DetailsField label="Description" value={project.description} />
          <DetailsField label="Environment" value={project.environment_name} />
          <DetailsField label="Status">
            <StatusBadge
              status={project.status}
              type="project"
              environment={project.environment_name as EnvironmentName}
            />
          </DetailsField>
          {project.redcap_project_id != null && (
            <DetailsField label="REDCap Project ID" value={String(project.redcap_project_id)} />
          )}
          <DetailsField label="Study" value={project.study_title} />
          <DetailsField label="Linked TRE Projects">
            <LinkedProjects
              key={`${project.id}-tre`}
              ids={project.project_tre_ids}
              environment="ARC Trusted Research Environment"
            />
          </DetailsField>
          <DetailsField label="Linked DSH Projects">
            <LinkedProjects key={`${project.id}-dsh`} ids={project.project_dsh_ids} environment="Data Safe Haven" />
          </DetailsField>
          {project.study_owner && (
            <DetailsField label="Study Owner">
              {project.study_owner.name
                ? `${project.study_owner.name} (${project.study_owner.username})`
                : project.study_owner.username}
            </DetailsField>
          )}
        </Box>
      )}
      {showCreateConfirm && (
        <Dialog setDialogOpen={(open) => !isCreating && setShowCreateConfirm(open)} cy="create-redcap-project-dialog">
          <div className={styles.dialog}>
            <h2>Create REDCap Project</h2>
            <p>
              This deploys <strong>{project.name}</strong> in REDCap. The linked TRE Projects and DSH projects within
              the same Study will be given access to it.
            </p>
            <p>This cannot be undone from the Portal.</p>
            <div className={styles.dialogActions}>
              <Button onClick={() => setShowCreateConfirm(false)} variant="secondary" disabled={isCreating}>
                Cancel
              </Button>
              <Button onClick={handleCreateInRedcap} disabled={isCreating} cy="confirm-create-redcap-project-button">
                {isCreating ? "Deploying..." : "Deploy in REDCap"}
              </Button>
            </div>
          </div>
        </Dialog>
      )}
      {tab === "assets" && (
        <Box>
          {project.assets && project.assets.length > 0 ? (
            <div className={styles.assets}>
              {project.assets.map((asset) => (
                <AssetCard key={asset.id} studyId={project.study_id} asset={asset} showRiskScore={false} />
              ))}
            </div>
          ) : (
            <p>No assets have been added to this project yet.</p>
          )}
        </Box>
      )}
    </>
  );
}
