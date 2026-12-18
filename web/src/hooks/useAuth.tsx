import { createContext, useContext, useEffect, useRef, useState } from "react";
import { getAuth } from "@/openapi";
import { Auth } from "@/openapi";

type AuthCtxValue = {
  authInProgress: boolean;
  isAuthed: boolean;
  userData: Auth | null;
  refreshAuth: () => Promise<void>;
  isIGStaff: boolean;
  isIGAdmin: boolean;
  isApprovedResearcher: boolean;
  isTreOpsStaff: boolean;
  isApprovedStaffResearcher: boolean;
  isAdmin: boolean;
  isIAO: boolean;
  isIAA: boolean;
  isDshOpsStaff: boolean;
  canSeeAllStudies: boolean;
  canSeeAllProjects: boolean;
  isProjectOwner: (id: string) => boolean;
};

const AuthCtx = createContext<AuthCtxValue>({
  authInProgress: true,
  isAuthed: false,
  userData: null,
  isIGStaff: false,
  isIGAdmin: false,
  isApprovedResearcher: false,
  isTreOpsStaff: false,
  isApprovedStaffResearcher: false,
  isIAO: false,
  isIAA: false,
  isAdmin: false,
  isDshOpsStaff: false,
  canSeeAllStudies: false,
  canSeeAllProjects: false,
  isProjectOwner: () => false,
  refreshAuth: () => Promise.resolve(),
});

export const useAuth = () => useContext(AuthCtx);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [authInProgress, setAuthInProgress] = useState(true);
  const [isAuthed, setIsAuthed] = useState(false);
  const [userData, setUserData] = useState<Auth | null>(null);

  const cancelled = useRef(false);
  const isAdmin = userData?.roles.includes("admin") ?? false;
  const isIGStaff = (userData?.roles.includes("ig-admin") || userData?.roles.includes("ig-ops-staff")) ?? false;
  const isIGAdmin = userData?.roles.includes("ig-admin") ?? false;
  const isTreOpsStaff = userData?.roles.includes("tre-ops-staff") ?? false;
  const isDshOpsStaff = userData?.roles.includes("dsh-ops-staff") ?? false;
  const isApprovedResearcher = userData?.roles.includes("approved-researcher") ?? false;
  const isApprovedStaffResearcher = userData?.roles.includes("approved-staff-researcher") ?? false;
  const isIAO = userData?.roles.includes("information-asset-owner") ?? false;
  const isIAA = userData?.roles.includes("information-asset-administrator") ?? false;
  const canSeeAllStudies = isIGStaff || isIGAdmin || isTreOpsStaff || isDshOpsStaff || isAdmin;
  const canSeeAllProjects = isIGStaff || isIGAdmin || isTreOpsStaff || isDshOpsStaff || isAdmin;
  const isProjectOwner = (projectId: string) =>
    (userData?.roles as string[] | undefined)?.includes(`project_${projectId}_owner`) ?? false;

  const refreshAuth = async () => {
    try {
      const response = await getAuth();

      if (!cancelled.current && response.response && response.response.status === 200 && response.data) {
        setIsAuthed(true);
        setUserData(response.data);
      } else if (!cancelled.current) {
        setIsAuthed(false);
      }
    } catch (err) {
      if (!cancelled.current) {
        console.error("Profile fetch error:", err);
        setIsAuthed(false);
      }
    } finally {
      if (!cancelled.current) setAuthInProgress(false);
    }
  };

  useEffect(() => {
    // Auth state is updated from the request result or its error/finally handlers.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    refreshAuth();

    return () => {
      cancelled.current = true;
    };
  }, []);

  return (
    <AuthCtx.Provider
      value={{
        authInProgress,
        isAuthed,
        userData,
        refreshAuth,
        isAdmin,
        isIGStaff,
        isIGAdmin,
        isApprovedResearcher,
        isTreOpsStaff,
        isApprovedStaffResearcher,
        isIAO,
        isIAA,
        isDshOpsStaff,
        canSeeAllStudies,
        canSeeAllProjects,
        isProjectOwner,
      }}
    >
      {children}
    </AuthCtx.Provider>
  );
}
