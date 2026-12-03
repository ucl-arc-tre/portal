import { useState } from "react";
import { useRouter } from "next/router";
import { useAuth } from "@/hooks/useAuth";
import {
  postProjectsTreAdminByProjectIdApprove,
  patchProjectsTreByProjectIdByStatus,
  Study,
  deleteProjectsTreByProjectId,
  ProjectTre,
} from "@/openapi";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";

import Title from "@/components/ui/Title";
import LoginFallback from "@/components/ui/LoginFallback";
import Loading from "@/components/ui/Loading";
import Button from "@/components/ui/Button";
import ProjectForm from "@/components/projects/ProjectForm";
import styles from "./ManageProjectTRE.module.css";
import Box from "@/components/ui/Box";
import Error from "@/components/ui/Error";
import Dialog from "@/components/ui/Dialog";
import { Alert, AlertMessage } from "@/components/ui/uikitExports";
import { defaultDesktopInstance, hpcDesktopInstances } from "@/components/projects/tre/desktops";
import AssetCard from "@/components/assets/AssetCard";
import DetailsField from "@/components/ui/DetailsField";
import StatusBadge from "@/components/ui/StatusBadge";
import ProjectMember from "../ProjectMember";
import TabCollection from "@/components/ui/TabCollection";
import { projectAccessReviewWarningRequired } from "@/components/shared/exports";
import ProjectAccessReview from "../ProjectAccessReview";
import { HelperText } from "@/components/ui/uikitExports";
import PageHeader from "@/components/ui/PageHeader";

type Props = {
  project: ProjectTre;
  fetchData: () => void;
};

export default function ManageProjectTRE(props: Props) {
  const { project, fetchData } = props;

  const { authInProgress, isAuthed, userData, isAdmin, isTreOpsStaff, isIGAdmin } = useAuth();
  const [error, setError] = useState<string | null>(null);
  const [isApproving, setIsApproving] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [showEditForm, setShowEditForm] = useState(false);
  const [deleting, setDeleting] = useState<boolean>(false);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [requestingDeletion, setRequestingDeletion] = useState<boolean>(false);
  const [showRequestDeletionConfirm, setShowRequestDeletionConfirm] = useState(false);
  const [requestDeletionError, setRequestDeletionError] = useState<string | null>(null);

  const editingEnabled =
    project.status === "incomplete" ||
    (project.status === "deployed" && process.env.NEXT_PUBLIC_ENABLE_DEPLOYED_TRE_PROJECT_EDIT === "true");
  const projectId = project.id;
  const canApprove = (isAdmin || isTreOpsStaff) && project.creator.username !== userData?.username;
  const canEdit =
    isAdmin ||
    project.creator.username == userData?.username ||
    (userData?.roles as string[]).includes(`project_${project.id}_owner`);

  const canRequestProjectDeletion = canEdit || isIGAdmin;

  // Incomplete and Pending Approval projects have nothing in the TRE environment to tear down,
  // so they use the immediate hard-delete section below instead of this request-and-wait flow.
  const deletionRequestEnabled = process.env.NEXT_PUBLIC_ENABLE_TRE_PROJECT_DELETION_REQUEST === "true";
  const canRequestDeletion = deletionRequestEnabled && canRequestProjectDeletion && project.status === "deployed";

  // prepare the approved study for edit form
  const approvedStudy = project ? [{ id: project.study_id, title: project.study_title } as Study] : [];

  const handleSubmit = async () => {
    if (!projectId || typeof projectId !== "string") return;

    setIsSubmitting(true);
    setError(null);

    try {
      const response = await patchProjectsTreByProjectIdByStatus({
        path: { projectId, status: "pending" },
      });

      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setError(`Failed to submit project: ${errorMsg}`);
        return;
      }
      fetchData();
    } catch (err) {
      console.error("Failed to submit project:", err);
      setError("Failed to submit project. Please try again.");
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleApprove = async () => {
    if (!projectId || typeof projectId !== "string") return;

    setIsApproving(true);
    setError(null);

    try {
      const response = await postProjectsTreAdminByProjectIdApprove({
        path: { projectId },
      });

      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setError(`Failed to approve project: ${errorMsg}`);
        return;
      }
      fetchData();
    } catch (err) {
      console.error("Failed to approve project:", err);
      setError("Failed to approve project. Please try again.");
    } finally {
      setIsApproving(false);
    }
  };

  const handleProjectCreated = () => {
    setShowEditForm(false);
    if (projectId) {
      fetchData();
    }
  };

  const handleCancelCreate = () => {
    setShowEditForm(false);
  };

  const handleConfirmDelete = async () => {
    if (!projectId) return;

    setDeleting(true);
    setDeleteError(null);

    try {
      const response = await deleteProjectsTreByProjectId({
        path: { projectId: projectId as string },
      });

      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setDeleteError(`Failed to delete project: ${errorMsg}`);
        return;
      }

      setShowDeleteConfirm(false);
      router.push("/projects");
    } catch (error) {
      console.error("Failed to delete project:", error);
      setDeleteError("Failed to delete project. Please try again.");
    } finally {
      setDeleting(false);
    }
  };

  const handleCancelDelete = () => {
    setShowDeleteConfirm(false);
    setDeleteError(null);
  };

  const handleDeleteClick = () => {
    setShowDeleteConfirm(true);
    setDeleteError(null);
  };

  const handleRequestDeletionClick = () => {
    setShowRequestDeletionConfirm(true);
    setRequestDeletionError(null);
  };

  const handleCancelRequestDeletion = () => {
    setShowRequestDeletionConfirm(false);
    setRequestDeletionError(null);
  };

  const handleConfirmRequestDeletion = async () => {
    if (!projectId) return;

    setRequestingDeletion(true);
    setRequestDeletionError(null);

    try {
      const response = await patchProjectsTreByProjectIdByStatus({
        path: { projectId: projectId as string, status: "pending-deletion" },
      });

      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setRequestDeletionError(`Failed to request project deletion: ${errorMsg}`);
        return;
      }

      setShowRequestDeletionConfirm(false);
      fetchData();
    } catch (err) {
      console.error("Failed to request project deletion:", err);
      setRequestDeletionError("Failed to request project deletion. Please try again.");
    } finally {
      setRequestingDeletion(false);
    }
  };

  const accessReviewEnabled = process.env.NEXT_PUBLIC_ENABLE_PROJECT_ACCESS_REVIEW === "true";
  const isApprovedOrLater =
    project.status !== "incomplete" && project.status !== "pending-approval" && project.status !== "deleted";
  const showAccessReviewWarning =
    accessReviewEnabled &&
    canEdit &&
    isApprovedOrLater &&
    (project.last_access_review == null || projectAccessReviewWarningRequired(project.last_access_review));

  const router = useRouter();
  const tab = (router.query.tab as "project" | "members" | "assets") ?? "project";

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

  if (!project) {
    return (
      <div>
        <Title text="Not Found" />
        <Error message="Project not found." />
        <Button onClick={() => router.push("/projects")} variant="secondary">
          Back to Projects
        </Button>
      </div>
    );
  }

  return (
    <>
      {showAccessReviewWarning && (
        <ProjectAccessReview projectId={project.id} environment="tre" successCallback={async () => fetchData()} />
      )}

      {canApprove && project.status === "pending-approval" && (
        <div className={styles["approval-section"]}>
          <p className={styles["approval-info"]}>
            Please review the below project details, members, and assets before approving this project.
          </p>
          <div className={styles["approval-actions"]}>
            <Button onClick={handleApprove} disabled={isApproving} size="large" cy="approve-project-button">
              {isApproving ? "Approving..." : "Approve Project"}
            </Button>
          </div>
        </div>
      )}

      <PageHeader title={project.name}>
        {editingEnabled && canEdit && project.status !== "incomplete" && (
          <Button onClick={() => setShowEditForm(true)} size="medium" variant="secondary" disabled={!editingEnabled}>
            Edit Project
          </Button>
        )}
      </PageHeader>

      <HelperText>Use this page to view your TRE Project members, configuration and request updates. </HelperText>

      <TabCollection
        tabs={[
          { name: "project", label: "Project Overview" },
          { name: "members", count: project.members?.length ?? 0 },
          { name: "assets", count: project.assets?.length ?? 0 },
        ]}
        defaultTab={tab}
      />

      {tab === "project" && (
        <Box>
          {!canApprove && canEdit && project.status === "incomplete" && (
            <Alert type="info" className={styles["review-hint"]}>
              <AlertMessage>
                Please review your project details below. Once you are satisfied with the information provided, submit
                your project and a member of the TRE team will review it.
              </AlertMessage>
            </Alert>
          )}

          <div className={styles.header}>
            <h2>{project.name}</h2>
            <div className={styles.buttons}>
              {editingEnabled && canEdit && (project.status !== "incomplete" || !canApprove) && (
                <Button onClick={() => setShowEditForm(true)} size="small" variant="secondary">
                  Edit Project
                </Button>
              )}
              {!canApprove && canEdit && project.status === "incomplete" && (
                <Button
                  onClick={handleSubmit}
                  disabled={isSubmitting}
                  size="small"
                  cy="mark-project-ready-for-review-button"
                >
                  {isSubmitting ? "Submitting..." : "Mark Ready for Review"}
                </Button>
              )}
            </div>
          </div>

          <DetailsField label="Environment" value={project.environment_name} />
          <DetailsField label="Status">
            <StatusBadge
              status={`${project.status}${project.is_pending_deployment_update ? " & pending update" : ""}`}
              type="project"
              environment={project.environment_name}
            />
          </DetailsField>
          <DetailsField
            label="Created by"
            value={
              project.creator.name ? `${project.creator.name} (${project.creator.username})` : project.creator.username
            }
          />
          <DetailsField label="Created" value={new Date(project.created_at).toLocaleDateString()} />
          <DetailsField label="Study" value={project.study_title} />
          {project.study_owner && (
            <DetailsField label="Study Owner">
              {project.study_owner.name
                ? `${project.study_owner.name} (${project.study_owner.username})`
                : project.study_owner.username}
            </DetailsField>
          )}

          <DetailsField label="Requested storage (GB)" value={project.requested_storage_gb ?? 100} />

          <DetailsField label="Number of members" value={project.members ? project.members.length : 0} />
          <DetailsField label="Number of Assets" value={project.assets ? project.assets.length : 0} />

          <DetailsField
            label="Number of approvals required for egress"
            value={`${project.num_required_egress_approvals}`}
          />
          <DetailsField
            label="External encryption enabled"
            value={project.external_encryption_enabled ? "Yes" : "No"}
          />
          <DetailsField label="Airlock outbound whitelist">
            {project.airlock_outbound_whitelist && project.airlock_outbound_whitelist.length > 0 ? (
              <ul className={styles["field-list"]}>
                {project.airlock_outbound_whitelist.map((entry, index) => (
                  <li key={index} className={styles["field-item"]}>
                    {entry}
                  </li>
                ))}
              </ul>
            ) : (
              <p className={styles["empty-message"]}>No IPs or FQDNs have been whitelisted for this project.</p>
            )}
          </DetailsField>

          <DetailsField label="Airlock SSH whitelist">
            {project.airlock_ssh_whitelist && project.airlock_ssh_whitelist.length > 0 ? (
              <ul className={styles["field-list"]}>
                {project.airlock_ssh_whitelist.map((entry, index) => (
                  <li key={index} className={styles["field-item"]}>
                    {entry}
                  </li>
                ))}
              </ul>
            ) : (
              <p className={styles["empty-message"]}>No IPs or FQDNs have been whitelisted for this project.</p>
            )}
          </DetailsField>
        </Box>
      )}

      {tab === "project" &&
        !canApprove &&
        canEdit &&
        !project.deployed_version_updated_at &&
        (project.status === "incomplete" || project.status === "pending-approval") && (
          <Box>
            <section aria-labelledby="delete-project-heading">
              <div className={styles["delete-section-header"]}>
                <h2 id="delete-project-heading">Deletion</h2>
                <Button onClick={handleDeleteClick} size="small" disabled={deleting} variant="secondary-destructive">
                  {deleting ? "Deleting..." : "Delete"}
                </Button>
              </div>
              <Alert type="warning">
                <AlertMessage>
                  This is a destructive operation. <strong>All project data will be lost.</strong> Deleting this project
                  also removes its links to members, assets, and configuration.
                </AlertMessage>
              </Alert>
            </section>
          </Box>
        )}

      {tab === "project" && canRequestDeletion && (
        <Box>
          <section aria-labelledby="request-deletion-heading">
            <div className={styles["delete-section-header"]}>
              <h2 id="request-deletion-heading">Deletion</h2>
              <Button
                onClick={handleRequestDeletionClick}
                size="small"
                disabled={requestingDeletion}
                variant="secondary-destructive"
              >
                {requestingDeletion ? "Requesting..." : "Request Deletion"}
              </Button>
            </div>
            <Alert type="warning">
              <AlertMessage>
                Requesting deletion <strong>cannot be undone</strong>. Once approved, this project and its data will be
                permanently removed.
              </AlertMessage>
            </Alert>
          </section>
        </Box>
      )}

      {tab === "members" && (
        <Box>
          <div>
            {project.members && project.members.length > 0 ? (
              <ul className={styles["field-list"]}>
                {project.members.map((member, index) => (
                  <ProjectMember member={member} key={index}>
                    {member.desktop_config && (
                      <div className={styles["desktop-configuration"]}>
                        <strong>Desktop configuration:</strong>
                        <p>
                          {hpcDesktopInstances.find(
                            (instance) => instance.aws_value == member.desktop_config?.hpc_instance_type
                          )?.label || defaultDesktopInstance.label + " (default)"}
                        </p>
                      </div>
                    )}
                  </ProjectMember>
                ))}
              </ul>
            ) : (
              <p className={styles["empty-message"]}>No members have been added to this project yet.</p>
            )}
          </div>
        </Box>
      )}

      {tab === "assets" && (
        <Box>
          {project.assets && project.assets.length > 0 ? (
            <div className={styles["assets-grid"]}>
              {project.assets?.map((asset) => (
                <AssetCard key={asset.id} studyId={project.study_id} asset={asset} showRiskScore={false} />
              ))}
            </div>
          ) : (
            <p className={styles["empty-message"]}>No assets have been added to this project yet.</p>
          )}
        </Box>
      )}

      {showEditForm && project && (
        <ProjectForm
          approvedStudies={approvedStudy}
          editingProject={project}
          handleProjectCreated={() => handleProjectCreated()}
          handleCancelCreate={() => handleCancelCreate()}
        />
      )}

      {showDeleteConfirm && (
        <Dialog setDialogOpen={handleCancelDelete}>
          <div className={styles["delete-dialog"]}>
            <h2>Delete Project</h2>
            <p>
              Are you sure you want to delete project <strong>{project.name}</strong>?
            </p>
            <p>This action will delete the project and remove the links to its associated data including:</p>
            <ul>
              <li>Project members and their roles</li>
              <li>Linked assets</li>
              <li>Project configuration</li>
            </ul>

            {deleteError && <Error message={deleteError} />}

            <div className={styles["delete-actions"]}>
              <Button onClick={handleCancelDelete} variant="secondary" disabled={!!deleting}>
                Cancel
              </Button>
              <Button onClick={handleConfirmDelete} variant="primary-destructive" disabled={!!deleting}>
                {deleting ? "Deleting..." : "Delete Project"}
              </Button>
            </div>
          </div>
        </Dialog>
      )}

      {showRequestDeletionConfirm && (
        <Dialog setDialogOpen={handleCancelRequestDeletion}>
          <div className={styles["delete-dialog"]}>
            <h2>Request Project Deletion</h2>
            <p>
              Are you sure you want to request deletion of project <strong>{project.name}</strong>?
            </p>
            <p>
              This cannot be undone. The project will be marked as pending deletion, and the TRE team will process its
              removal.
            </p>

            {requestDeletionError && <Error message={requestDeletionError} />}

            <div className={styles["delete-actions"]}>
              <Button onClick={handleCancelRequestDeletion} variant="secondary" disabled={!!requestingDeletion}>
                Cancel
              </Button>
              <Button
                onClick={handleConfirmRequestDeletion}
                variant="primary-destructive"
                disabled={!!requestingDeletion}
              >
                {requestingDeletion ? "Requesting..." : "Request Deletion"}
              </Button>
            </div>
          </div>
        </Dialog>
      )}
    </>
  );
}
