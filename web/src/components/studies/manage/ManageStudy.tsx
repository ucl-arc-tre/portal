import { useEffect, useState } from "react";
import { useRouter } from "next/router";
import {
  Asset,
  Contract,
  Project,
  getStudiesByStudyIdAgreements,
  getStudiesByStudyIdAssets,
  getStudiesByStudyIdContracts,
  getStudiesByStudyIdFeedback,
  Study,
  StudyAgreements,
  StudyFeedbackEntry,
} from "@/openapi";
import { getAllProjects } from "@/lib/projects";
import StudyOverview from "./StudyOverview";
import StudySetupSteps from "./StudySetupSteps";
import StudyTabs from "./StudyTabs";
import AdminReview from "./AdminReview";
import Assets from "../../assets/Assets";
import ContractManagement from "../../contracts/ContractManagement";
import ProjectCardsList from "../../projects/ProjectCardsList";
import { useAuth } from "@/hooks/useAuth";
import { extractErrorMessage, responseIsError } from "@/lib/errorHandler";
import Error from "../../ui/Error";
import Loading from "../../ui/Loading";
import { studySignoffWarningRequired } from "../../shared/exports";
import StudyAffirmation from "./StudyAffirmation";
import TextLink from "@/components/ui/TextLink";
import { Alert, AlertMessage, HelperText } from "../../ui/uikitExports";
import HelperBlock from "@/components/ui/HelperBlock";

type ManageStudyProps = {
  study: Study;
  fetchStudy: (id: string) => Promise<void>;
};

const helperText = `Use this page to manage the Study's details and related Assets, Contracts and Projects.
`;
const tellMeMore = (
  <>
    Any actions requiring your attention are shown below and are highlighted with a warning icon in the relevant tabs
    below. <br></br>
    When registering a new Study, mark the Study as Ready for Review once all required information has been provided.
    The Information Governance team will then review and provide feedback. <br></br>
    Studies are reviewed and reaffirmed annually, and should be updated whenever significant changes occur, such as
    changes to Assets, Contracts, or research activities in Projects.
  </>
);

export default function ManageStudy({ study, fetchStudy }: ManageStudyProps) {
  const { userData, isIGStaff, isIAO } = useAuth();

  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [assets, setAssets] = useState<Asset[]>([]);
  const [projects, setProjects] = useState<Project[]>([]);
  const [agreements, setAgreements] = useState<StudyAgreements | null>(null);
  const [feedbackHistory, setFeedbackHistory] = useState<StudyFeedbackEntry[]>([]);

  const hasAsset = assets.length > 0;
  const hasAgreed = agreements && userData && agreements.usernames.includes(userData.username);
  const studyStepsCompleted = isLoading ? null : hasAsset && hasAgreed;

  const unagreedAdminUsernames = agreements
    ? study.additional_study_admin_usernames.filter((user) => !agreements.usernames.includes(user))
    : [];

  const router = useRouter();
  const tab = (router.query.tab as "study" | "projects" | "assets" | "contracts") ?? "study";

  const isOwnStudy = study.owner_username === userData?.username;
  const isStudyOwner = userData && isIAO && isOwnStudy;
  const isStudyAdmin = study.additional_study_admin_usernames.includes(userData?.username ?? "");

  const showSignoffWarning =
    isStudyOwner &&
    study.approval_status === "Approved" &&
    study.last_signoff != null &&
    studySignoffWarningRequired(study.last_signoff);

  const fetchStudyContents = async () => {
    setError(null);
    setIsLoading(true);

    try {
      const [assetsResponse, contractsResponse, agreementsResponse, projectsResponse, feedbackResponse] =
        await Promise.all([
          getStudiesByStudyIdAssets({ path: { studyId: study.id } }),
          getStudiesByStudyIdContracts({ path: { studyId: study.id } }),
          getStudiesByStudyIdAgreements({ path: { studyId: study.id } }),
          getAllProjects(),
          getStudiesByStudyIdFeedback({ path: { studyId: study.id } }),
        ]);

      if (responseIsError(assetsResponse) || !assetsResponse.data) {
        const errorMsg = extractErrorMessage(assetsResponse);
        setError(`Failed to load Information Assets: ${errorMsg}`);
        return;
      }

      if (responseIsError(contractsResponse) || !contractsResponse.data) {
        const errorMsg = extractErrorMessage(contractsResponse);
        setError(`Failed to load contracts: ${errorMsg}`);
        return;
      }

      if (responseIsError(agreementsResponse) || !agreementsResponse.data) {
        const errorMsg = extractErrorMessage(agreementsResponse);
        setError(`Failed to load agreements: ${errorMsg}`);
        return;
      }

      if (responseIsError(projectsResponse) || !projectsResponse.data) {
        const errorMsg = extractErrorMessage(projectsResponse);
        setError(`Failed to load projects: ${errorMsg}`);
        return;
      }

      if (responseIsError(feedbackResponse) || !feedbackResponse.data) {
        const errorMsg = extractErrorMessage(feedbackResponse);
        setError(`Failed to load feedback history: ${errorMsg}`);
        return;
      }

      setAssets(assetsResponse.data);
      setContracts(contractsResponse.data);
      setAgreements(agreementsResponse.data);
      setProjects(projectsResponse.data.filter((project) => project.study_id === study.id));
      setFeedbackHistory(feedbackResponse.data);
    } catch (error) {
      console.error("Failed to get study contents:", error);
      setError("Failed to load study contents. Please try again later.");
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    if (study.id) {
      // A different study starts a new request, clearing errors and showing loading immediately.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      fetchStudyContents();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [study.id]);

  if (!userData) return null;
  if (isLoading) return <Loading message="Loading study..." />;

  if (error) {
    return <Error message={error} />;
  }

  if (studyStepsCompleted === false && (!isIGStaff || isOwnStudy || isStudyAdmin)) {
    return (
      <StudySetupSteps
        study={study}
        assets={assets}
        setAssets={setAssets}
        onStepsComplete={() => {
          fetchStudyContents();
        }}
      />
    );
  }

  return (
    <>
      <HelperBlock text={helperText} tellMeMore={tellMeMore} />

      {showSignoffWarning && (
        <StudyAffirmation studyId={study.id} successCallback={() => fetchStudy(study.id)} isReaffirmation />
      )}

      {isIGStaff &&
        (isOwnStudy || isStudyAdmin) &&
        (study.approval_status === "Pending" || study.approval_status === "Rejected") && (
          <Alert type="info">
            <AlertMessage>
              You cannot review or approve a study you own or are an administrator of, please ask another member of the
              IG team to provide a review.
            </AlertMessage>
          </Alert>
        )}

      {isIGStaff && !isOwnStudy && !isStudyAdmin && (
        <AdminReview
          study={study}
          unagreedAdminUsernames={unagreedAdminUsernames}
          onReviewComplete={() => fetchStudy(study.id)}
          feedbackHistory={feedbackHistory}
        />
      )}

      <StudyTabs
        assets={assets}
        contracts={contracts}
        projects={projects}
        tab={tab}
        ownerIsNotStaff={study.owner?.is_staff === false}
        isStudyClosed={study.lifecycle_status === "closed"}
      />

      {tab === "study" && (
        <StudyOverview
          study={study}
          assets={assets}
          fetchStudy={fetchStudy}
          unagreedAdminUsernames={unagreedAdminUsernames}
          feedbackHistory={feedbackHistory}
        />
      )}

      {tab === "assets" && <Assets study={study} assets={assets} setAssets={setAssets} />}

      {tab === "contracts" && (
        <ContractManagement
          study={study}
          contracts={contracts}
          someAssetsRequireContracts={assets.some((asset) => asset.requires_contract)}
          fetchStudyContents={fetchStudyContents}
        />
      )}

      {tab === "projects" && (
        <>
          <HelperText>
            {projects.length === 0
              ? "No Projects have been created for this Study yet."
              : "Only Projects for this Study are shown here."}{" "}
            {study.approval_status === "Approved" ? (
              <>
                Visit the{" "}
                <TextLink href="/projects" data-cy="projects-page">
                  Projects
                </TextLink>{" "}
                page to see the full list of everything you have access to, or create a{" "}
                <TextLink href="/projects?create=true">new Project</TextLink>
              </>
            ) : (
              "Once the study is approved you will be able to create a project."
            )}
          </HelperText>
          <br></br>
          <ProjectCardsList projects={projects} />
        </>
      )}
    </>
  );
}
