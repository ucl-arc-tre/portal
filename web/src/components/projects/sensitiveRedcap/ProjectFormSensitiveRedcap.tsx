import { useEffect } from "react";
import { Controller, useFormContext, useWatch } from "react-hook-form";
import { Alert, AlertMessage, HelperText, Label, Textarea } from "@/components/ui/uikitExports";
import ErrorMessage from "@/components/ui/Error";
import { Project } from "@/openapi";
import { ProjectFormData } from "@/types/projects";
import styles from "./ProjectFormSensitiveRedcap.module.css";

type Props = {
  projects: Project[] | null;
  projectsError: string | null;
  fieldsDisabled: boolean;
  setCanSubmit: (canSubmit: boolean) => void;
};

const linkedProjectFields = [
  {
    name: "sensitiveRedcap.projectTreIds",
    label: "Linked TRE Projects",
    environment: "ARC Trusted Research Environment",
  },
  {
    name: "sensitiveRedcap.projectDshIds",
    label: "Linked DSH Projects",
    environment: "Data Safe Haven",
  },
] as const;

export default function ProjectFormSensitiveRedcap({ projects, projectsError, fieldsDisabled, setCanSubmit }: Props) {
  const { control } = useFormContext<ProjectFormData>();
  const [projectTreIds, projectDshIds] = useWatch({
    control,
    name: ["sensitiveRedcap.projectTreIds", "sensitiveRedcap.projectDshIds"],
  });
  const hasLinkedProjects = projectTreIds.length > 0 || projectDshIds.length > 0;

  useEffect(() => {
    setCanSubmit(hasLinkedProjects);
  }, [hasLinkedProjects, setCanSubmit]);

  useEffect(() => {
    return () => setCanSubmit(true);
  }, [setCanSubmit]);

  return (
    <section className={styles.section} aria-label="Sensitive REDCap project details">
      <div className="field">
        <Label htmlFor="redcap-description">Description</Label>
        <Controller
          name="description"
          control={control}
          render={({ field }) => <Textarea {...field} id="redcap-description" disabled={fieldsDisabled} />}
        />
        <HelperText>Please add a description of the project including the data that will be collected.</HelperText>
      </div>
      {projectsError && <ErrorMessage message={projectsError} />}

      {linkedProjectFields.map(({ name, label, environment }) => {
        const options = projects?.filter((project) => project.environment_name === environment) ?? [];
        return (
          <div
            className="field"
            role="group"
            aria-labelledby={`${name}-label`}
            key={name}
            aria-describedby={`${name}-help`}
          >
            <Label id={`${name}-label`}>{label}</Label>
            <div className={styles.content}>
              <Controller
                name={name}
                control={control}
                render={({ field }) => (
                  <div className={styles.group}>
                    {options.map((project) => (
                      <Label className={styles.option} key={project.id} htmlFor={`${name}-${project.id}`}>
                        <input
                          id={`${name}-${project.id}`}
                          type="checkbox"
                          disabled={fieldsDisabled || projects === null || !!projectsError}
                          name={field.name}
                          value={project.id}
                          ref={field.ref}
                          onBlur={field.onBlur}
                          checked={field.value.includes(project.id)}
                          onChange={(event) =>
                            field.onChange(
                              event.target.checked
                                ? [...field.value, project.id]
                                : field.value.filter((id) => id !== project.id)
                            )
                          }
                        />
                        {project.name}
                      </Label>
                    ))}
                  </div>
                )}
              />
              <HelperText id={`${name}-help`}>
                {projectsError
                  ? "Projects could not be loaded."
                  : projects === null
                    ? "Loading projects..."
                    : options.length === 0
                      ? "No projects available to link."
                      : "Select at least one TRE or DSH project. Click again to deselect."}
              </HelperText>
            </div>
          </div>
        );
      })}

      {!hasLinkedProjects && (
        <Alert type="warning">
          <AlertMessage>A linked TRE or DSH project is required before submitting.</AlertMessage>
        </Alert>
      )}
    </section>
  );
}
