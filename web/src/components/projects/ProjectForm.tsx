import { useState, useEffect, useRef } from "react";
import { FormProvider, useForm, useWatch } from "react-hook-form";
import {
  postProjectsTre,
  postProjectsSensitiveredcap,
  putProjectsSensitiveredcapByProjectId,
  putProjectsTreByProjectId,
  ProjectTreRequest,
  Study,
  Environment,
  getStudiesByStudyIdAssets,
  Asset,
  getEnvironments,
  ProjectTreMember,
  ProjectTre,
  Project,
} from "@/openapi";
import { AnyProject, AnyProjectRoleName, ProjectFormData } from "@/types/projects";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import { getAllProjects } from "@/lib/projects";
import Button from "../ui/Button";
import Dialog from "../ui/Dialog";

import styles from "./ProjectForm.module.css";
import ProjectFormStep1 from "./ProjectFormStep1";
import ProjectTREStep from "./tre/ProjectFormTRE";
import ProjectFormSensitiveRedcap from "./sensitiveRedcap/ProjectFormSensitiveRedcap";
import ErrorMessage from "../ui/Error";

type Props = {
  approvedStudies: Study[];
  handleProjectCreated: () => void;
  handleCancelCreate: () => void;
  editingProject?: AnyProject | null;
};

function uniqueNonEmptyValues(array?: { value: string }[]): string[] {
  if (!array) {
    return [];
  }
  return [...new Set(array.map((item) => item.value.trim()).filter((item) => item !== ""))];
}

export default function ProjectForm({
  approvedStudies,
  handleProjectCreated,
  handleCancelCreate,
  editingProject,
}: Props) {
  const [canSubmit, setCanSubmit] = useState(true);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [environments, setEnvironments] = useState<Environment[] | null>(null);
  const [environmentsError, setEnvironmentsError] = useState<string | null>(null);
  const [assets, setAssets] = useState<Asset[] | null>(null);
  const [linkedProjects, setLinkedProjects] = useState<Project[] | null>(null);
  const [linkedProjectsError, setLinkedProjectsError] = useState<string | null>(null);
  const [currentStep, setCurrentStep] = useState(1);
  const dialogContentRef = useRef<HTMLDivElement | null>(null);

  const totalSteps = 2;

  const methods = useForm<ProjectFormData>({
    mode: "onChange",
    defaultValues: {
      name: "",
      description: "",
      sensitiveRedcap: { projectTreIds: [], projectDshIds: [] },
      studyId: "",
      environmentId: "",
      assetIds: [],
      members: [],
      tre: { requestedStorageGb: 100 },
    },
  });
  const {
    handleSubmit,
    setValue,
    trigger,
    control,
    formState: { isValid },
  } = methods;

  const selectedStudyId = useWatch({ control, name: "studyId" });
  const selectedEnvironmentId = useWatch({ control, name: "environmentId" });
  const selectedEnvironment = environments?.find((env) => env.id === selectedEnvironmentId);
  const isTREProject = selectedEnvironment?.name == "ARC Trusted Research Environment";
  const isDSHProject = selectedEnvironment?.name == "Data Safe Haven";
  const isSensitiveRedcapProject = selectedEnvironment?.name == "Sensitive REDCap";

  useEffect(() => {
    if (!editingProject) {
      setValue("sensitiveRedcap.projectTreIds", []);
      setValue("sensitiveRedcap.projectDshIds", []);
    }

    if (!isSensitiveRedcapProject) return;
    let cancelled = false;

    const fetchProjects = async () => {
      setLinkedProjects(null);
      setLinkedProjectsError(null);
      try {
        const response = await getAllProjects();
        if (cancelled) return;
        if (responseIsError(response) || !response.data) {
          setLinkedProjectsError(`Failed to load linked projects: ${extractErrorMessage(response)}`);
          return;
        }
        setLinkedProjects(response.data.filter((project) => project.study_id === selectedStudyId));
      } catch {
        if (!cancelled) setLinkedProjectsError("Failed to load linked projects. Please reopen the form to try again.");
      }
    };

    void fetchProjects();
    return () => {
      cancelled = true;
    };
  }, [isSensitiveRedcapProject, selectedStudyId, setValue, editingProject]);

  const fieldsDisabled = isSubmitting;
  const editing = editingProject !== null && editingProject !== undefined;

  useEffect(() => {
    const fetchEnvironments = async () => {
      setEnvironments(null);
      setEnvironmentsError(null);
      try {
        const response = await getEnvironments();
        if (responseIsError(response) || !response.data) {
          const errorMsg = extractErrorMessage(response);
          setEnvironmentsError(`Failed to load environments: ${errorMsg}`);
          return;
        }
        setEnvironments(response.data);
      } catch (error) {
        console.error("Failed to fetch environments:", error);
        setEnvironmentsError("Failed to load environments. Please try again later.");
        setEnvironments([]);
      }
    };

    fetchEnvironments();
  }, []);

  // Populate form with existing project data when editing
  useEffect(() => {
    if (editingProject) {
      setValue("name", editingProject.name);
      setValue("studyId", editingProject.study_id);
      if ("project_tre_ids" in editingProject) {
        setValue("description", editingProject.description);
        setValue("sensitiveRedcap.projectTreIds", editingProject.project_tre_ids);
        setValue("sensitiveRedcap.projectDshIds", editingProject.project_dsh_ids);
      }

      const environment = environments?.find((env) => env.name === editingProject.environment_name);
      if (environment) {
        setValue("environmentId", environment.id);
      }

      const projectAssetIds = editingProject.assets?.map((asset) => ({ value: asset.id })) || [];
      setValue("assetIds", projectAssetIds);

      const projectMembers =
        ("members" in editingProject ? editingProject.members : [])?.map((member) => ({
          username: member.user.username,
          roles: member.roles as AnyProjectRoleName[],
        })) || [];
      setValue("members", projectMembers);

      if (isTREProject) {
        const editingTREProject = editingProject as ProjectTre;
        setValue("tre.requestedStorageGb", editingTREProject.requested_storage_gb ?? 100);
        setValue("tre.numRequiredEgressApprovals", `${editingTREProject.num_required_egress_approvals}`);
        setValue("tre.externalEncryptionEnabled", editingTREProject.external_encryption_enabled ? "true" : "false");

        const hasOutboundWhitelist = (editingTREProject.airlock_outbound_whitelist ?? []).length > 0;
        setValue("tre.airlockExternalDataEnabled", hasOutboundWhitelist ? "true" : "false");
        setValue(
          "tre.airlockOutboundWhitelist",
          (editingTREProject.airlock_outbound_whitelist ?? []).map((value) => ({ value }))
        );

        const hasSSHWhitelist = (editingTREProject.airlock_ssh_whitelist ?? []).length > 0;
        setValue("tre.airlockSSHWhitelistEnabled", hasSSHWhitelist ? "true" : "false");
        setValue(
          "tre.airlockSSHWhitelist",
          (editingTREProject.airlock_ssh_whitelist ?? []).map((value) => ({ value }))
        );

        const hasHPCDesktops = editingTREProject.members.some((member) => member.desktop_config?.hpc_instance_type);
        setValue("tre.requiresHPCDesktops", hasHPCDesktops ? "true" : "false");

        const userConfig = editingTREProject.members.map((member) => ({
          username: member.user.username,
          hpcInstance: member.desktop_config?.hpc_instance_type,
        }));
        setValue("tre.userConfig", userConfig);
      }
    }
  }, [editingProject, setValue, environments, isTREProject]);

  useEffect(() => {
    if (!editingProject) {
      setValue("assetIds", []);
    }
  }, [selectedEnvironmentId, setValue, editingProject]);

  // fetch assets dynamically based on selected study
  useEffect(() => {
    const fetchAssets = async () => {
      if (!selectedStudyId || !selectedEnvironmentId) {
        setAssets([]);
        return;
      }

      setAssets(null);
      try {
        const response = await getStudiesByStudyIdAssets({
          path: { studyId: selectedStudyId },
        });

        if (responseIsError(response) || !response.data) {
          const errorMsg = extractErrorMessage(response);
          setError(`Failed to fetch assets: ${errorMsg}`);
          setAssets([]);
          return;
        }
        setAssets(response.data);
      } catch (error) {
        console.error("Failed to fetch assets:", error);
        setError("Failed to fetch assets. Please try again.");
        setAssets([]);
      }
    };

    fetchAssets();
  }, [selectedStudyId, selectedEnvironmentId]);

  useEffect(() => {
    dialogContentRef.current?.scrollTo({ top: 0, behavior: "auto" });
  }, [currentStep]);

  const nextStep = async () => {
    if (currentStep === totalSteps) return;

    // Validate step 1 fields before proceeding
    if (currentStep === 1) {
      const isValid = await trigger(["name", "studyId", "environmentId"]);
      if (!isValid) return;
    }

    setCurrentStep(currentStep + 1);
  };

  const prevStep = () => {
    if (currentStep !== 1) setCurrentStep(currentStep - 1);
  };

  const submitProject = async (data: ProjectFormData) => {
    setIsSubmitting(true);
    setError(null);

    try {
      // Find the selected environment to determine which endpoint to call
      if (!selectedEnvironment) throw new Error("Selected environment not found");

      const assetIds = data.assetIds.map((asset) => asset.value).filter((id) => id !== "");

      let response;

      switch (selectedEnvironment.name) {
        case "ARC Trusted Research Environment":
          if (!data.tre) {
            setError("Missing required TRE data");
            return;
          }

          const hasHPCDesktops = data.tre.requiresHPCDesktops === "true";
          const usersConfig = data.tre?.userConfig?.map((config) => ({
            username: config.username,
            desktop_config: {
              hpc_instance_type: hasHPCDesktops ? config.hpcInstance : "",
            },
          }));

          const treMembers: Array<ProjectTreMember> = data.members
            .filter((researcher) => researcher.username.trim() !== "")
            .map((researcher) => ({
              user: { username: researcher.username },
              roles: researcher.roles,
              desktop_config: usersConfig?.find((config) => config.username == researcher.username)?.desktop_config,
            }));

          const airlockOutboundWhitelist =
            data.tre.airlockExternalDataEnabled === "true"
              ? uniqueNonEmptyValues(data.tre.airlockOutboundWhitelist)
              : [];

          const airlockSSHWhitelist =
            data.tre.airlockSSHWhitelistEnabled === "true" ? uniqueNonEmptyValues(data.tre.airlockSSHWhitelist) : [];

          if (editingProject) {
            // Update existing project (only members and assets)
            response = await putProjectsTreByProjectId({
              path: { projectId: editingProject.id },
              body: {
                asset_ids: assetIds,
                members: treMembers,
                requested_storage_gb: data.tre.requestedStorageGb,
                num_required_egress_approvals: Number(data.tre.numRequiredEgressApprovals),
                external_encryption_enabled: data.tre.externalEncryptionEnabled === "true",
                airlock_outbound_whitelist: airlockOutboundWhitelist,
                airlock_ssh_whitelist: airlockSSHWhitelist,
              },
            });
          } else {
            // Create new project
            const requestBody: ProjectTreRequest = {
              name: data.name,
              study_id: data.studyId,
              asset_ids: assetIds,
              members: treMembers,
              requested_storage_gb: data.tre.requestedStorageGb,
              num_required_egress_approvals: Number(data.tre.numRequiredEgressApprovals),
              external_encryption_enabled: data.tre.externalEncryptionEnabled === "true",
              airlock_outbound_whitelist: airlockOutboundWhitelist,
              airlock_ssh_whitelist: airlockSSHWhitelist,
            };
            response = await postProjectsTre({ body: requestBody });
          }
          break;
        case "Sensitive REDCap": {
          const body = {
            description: data.description,
            project_tre_ids: data.sensitiveRedcap.projectTreIds,
            project_dsh_ids: data.sensitiveRedcap.projectDshIds,
            asset_ids: [...new Set(assetIds)],
          };
          response = editingProject
            ? await putProjectsSensitiveredcapByProjectId({
                path: { projectId: editingProject.id },
                body,
              })
            : await postProjectsSensitiveredcap({
                body: { ...body, name: data.name, study_id: data.studyId },
              });
          break;
        }
        case "Data Safe Haven":
          setEnvironmentsError(
            "DSH projects are not yet supported. Please use the Share Management Tool within the DSH or open a ticket on MyServices."
          );
        default:
          throw new Error(`Unknown environment: ${selectedEnvironment.name}`);
      }

      if (responseIsError(response)) {
        const errorMsg = extractErrorMessage(response);
        setError(errorMsg);
        return;
      }

      handleProjectCreated();
    } catch (error) {
      console.error(error);
      setError("Something went wrong. Failed to create or update project.");
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <Dialog setDialogOpen={handleCancelCreate} contentRef={dialogContentRef}>
      <div>
        <h2>{editingProject ? "Edit Project" : "Create New Project"}</h2>

        <div className={styles["step-progress"]}>
          {Array.from({ length: totalSteps }, (_, i) => i + 1).map((step) => (
            <div
              key={step}
              className={`${styles["step-dot"]} ${currentStep === step ? styles["active"] : ""} ${
                currentStep > step ? styles["completed"] : ""
              }`}
            />
          ))}
        </div>

        <FormProvider {...methods}>
          <form className="form" onSubmit={(e) => e.preventDefault()}>
            {currentStep === 1 && (
              <ProjectFormStep1
                approvedStudies={approvedStudies}
                assets={assets}
                environments={environments}
                environmentsError={environmentsError}
                fieldsDisabled={fieldsDisabled}
                editing={editing}
              />
            )}

            {currentStep === 2 && isTREProject && (
              <ProjectTREStep fieldsDisabled={fieldsDisabled} editingProject={editingProject as ProjectTre} />
            )}

            {currentStep === 2 && isSensitiveRedcapProject && (
              <ProjectFormSensitiveRedcap
                projects={linkedProjects}
                projectsError={linkedProjectsError}
                fieldsDisabled={fieldsDisabled}
                setCanSubmit={setCanSubmit}
              />
            )}

            {error && <ErrorMessage message={error} />}

            <div className={styles.actions}>
              {currentStep > 1 && (
                <Button type="button" variant="secondary" onClick={prevStep}>
                  ← Back
                </Button>
              )}

              {currentStep < totalSteps && !isDSHProject && (
                <Button type="button" onClick={nextStep} cy="next-form-page-button">
                  Next →
                </Button>
              )}

              {currentStep === totalSteps && (
                <Button
                  type="button"
                  disabled={isSubmitting || !isValid || !canSubmit}
                  onClick={handleSubmit((data) => submitProject(data))}
                  cy="submit-project-button"
                >
                  {isSubmitting
                    ? editingProject
                      ? "Updating..."
                      : "Saving..."
                    : editingProject
                      ? "Update Project"
                      : "Save Project"}
                </Button>
              )}
            </div>
          </form>
        </FormProvider>
      </div>
    </Dialog>
  );
}
