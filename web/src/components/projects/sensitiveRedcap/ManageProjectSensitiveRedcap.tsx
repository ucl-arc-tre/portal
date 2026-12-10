import { useEffect, useState } from "react";
import Link from "next/link";
import { responseIsError } from "@/lib/errorHandler";
import { useAuth } from "@/hooks/useAuth";
import { useRouter } from "next/router";
import {
  EnvironmentName,
  ProjectSensitiveRedCap,
  Study,
  getProjectsTreByProjectId,
  getProjectsDshByProjectId,
  postProjectsSensitiveredcapByProjectIdCreate,
} from "@/openapi";
import LoginFallback from "@/components/ui/LoginFallback";
import Loading from "@/components/ui/Loading";
import Box from "@/components/ui/Box";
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
import StatusBadge from "@/components/ui/StatusBadge";

type Props = {
  project: ProjectSensitiveRedCap;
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
  const [showCreateConfirm, setShowCreateConfirm] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const canEdit = isProjectOwner(project.id);
  // Projects being created in REDCap, or needing manual reconciliation, can't be edited
  const editingEnabled = project.status === "incomplete" || project.status === "deployed";
  const canCreateInRedcap = canEdit && project.status === "incomplete";
  const approvedStudies = [{ id: project.study_id, title: project.study_title } as Study];
  const router = useRouter();
  const tab = router.query.tab === "assets" ? "assets" : "project";

  const handleCreateInRedcap = async () => {
    setIsCreating(true);
    setCreateError(null);
    try {
      const response = await postProjectsSensitiveredcapByProjectIdCreate({ path: { projectId: project.id } });
      if (responseIsError(response)) {
        // The refetched status says what happened: back to incomplete (retry) or failed (needs the REDCap team)
        setCreateError("The project could not be created in REDCap.");
      }
    } catch (err) {
      console.error("Failed to create project in REDCap:", err);
      setCreateError("The project could not be created in REDCap.");
    } finally {
      setIsCreating(false);
      setShowCreateConfirm(false);
      fetchData();
    }
  };

  if (authInProgress) return <Loading />;
  if (!isAuthed) return <LoginFallback />;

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
                {isCreating ? "Creating in REDCap..." : "Create REDCap Project"}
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
          {canCreateInRedcap && createError && (
            <Alert type="error" className={styles.alert}>
              <AlertMessage>
                <span data-cy="redcap-create-error">{createError} Please try again.</span>
              </AlertMessage>
            </Alert>
          )}
          {canCreateInRedcap && !createError && (
            <Alert type="info" className={styles.alert}>
              <AlertMessage>
                Please review your project details below. Once you are satisfied, create the project in REDCap. The
                linked TRE and DSH projects will then be given access to it.
              </AlertMessage>
            </Alert>
          )}
          {project.status === "creating" && (
            <Alert type="info" className={styles.alert}>
              <AlertMessage>This project is being created in REDCap.</AlertMessage>
            </Alert>
          )}
          {project.status === "failed" && (
            <Alert type="error" className={styles.alert}>
              <AlertMessage>
                <span data-cy="redcap-create-failed">
                  Something went wrong while creating this project in REDCap. Please contact the REDCap team.
                </span>
              </AlertMessage>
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
          <DetailsField label="Status">
            <StatusBadge status={project.status} type="project" environment={project.environment_name} />
          </DetailsField>
        </Box>
      )}
      {showCreateConfirm && (
        <Dialog setDialogOpen={(open) => !isCreating && setShowCreateConfirm(open)} cy="create-redcap-project-dialog">
          <div className={styles.dialog}>
            <h2>Create REDCap Project</h2>
            <p>
              This creates <strong>{project.name}</strong> in REDCap. The linked TRE and DSH projects will be given
              access to it.
            </p>
            <p>This cannot be undone from the Portal.</p>
            <div className={styles.dialogActions}>
              <Button onClick={() => setShowCreateConfirm(false)} variant="secondary" disabled={isCreating}>
                Cancel
              </Button>
              <Button onClick={handleCreateInRedcap} disabled={isCreating} cy="confirm-create-redcap-project-button">
                {isCreating ? "Creating..." : "Create in REDCap"}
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
