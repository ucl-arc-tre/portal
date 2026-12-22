import { usePathname } from "next/navigation";
import styles from "./Nav.module.css";
import dynamic from "next/dynamic";
import { ReactElement } from "react";
import { client } from "@/openapi/client.gen";
import { useAuth } from "@/hooks/useAuth";
import { iconSizeSmall, MenuDivider } from "../ui/uikitExports";

const HomeIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Home), {
  ssr: false,
});
const AvatarIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Avatar), {
  ssr: false,
});
const FolderIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Folder), {
  ssr: false,
});
const FileIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.File), {
  ssr: false,
});
const PackageIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Package), {
  ssr: false,
});
const PaperclipIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Paperclip), {
  ssr: false,
});
const UsersIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Users), {
  ssr: false,
});
const LogoutIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.LogOut), {
  ssr: false,
});
const MetricsIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Disc), {
  ssr: false,
});
const GlossaryIcon = dynamic(() => import("uikit-react-public").then((mod) => mod.Icon.Type), {
  ssr: false,
});
const MenuSection = dynamic(() => import("uikit-react-public").then((mod) => mod.MenuNew.Section), {
  ssr: false,
});
const MenuHeading = dynamic(() => import("uikit-react-public").then((mod) => mod.MenuNew.Heading), {
  ssr: false,
});
const SecondaryMenuItem = dynamic(() => import("uikit-react-public").then((mod) => mod.MenuNew.SecondaryItem), {
  ssr: false,
});
const PrimaryMenuItem = dynamic(() => import("uikit-react-public").then((mod) => mod.MenuNew.PrimaryItem), {
  ssr: false,
});

type NavItemProps = {
  href: string;
  icon: ReactElement;
  title: string;
  additionalPaths?: string[];
};
function NavItem(NavItemProps: NavItemProps) {
  const { href, icon, title, additionalPaths = [] } = NavItemProps;
  const pathname = usePathname();
  const paths = [href, ...additionalPaths];
  const isActive = paths.some((path) =>
    path === "/" ? pathname === "/" : pathname === path || pathname.startsWith(`${path}/`)
  );

  return (
    <a href={href}>
      <PrimaryMenuItem active={isActive} icon={icon}>
        {title}
      </PrimaryMenuItem>
    </a>
  );
}

export default function Nav() {
  const logoutUrl = client.getConfig().baseUrl + "/logout";

  const {
    authInProgress,
    isIGStaff,
    isAdmin,
    isDshOpsStaff,
    isTreOpsStaff,
    isApprovedResearcher,
    isApprovedStaffResearcher,
    isIAO,
    isIAA,
  } = useAuth();
  if (authInProgress) return null;

  const canSeeStudies = isApprovedStaffResearcher || isAdmin || isIGStaff;
  const canSeeProjects = isApprovedResearcher || isAdmin || isTreOpsStaff || isDshOpsStaff || isIGStaff;
  const canSeePeople = isIAO || isIAA || isTreOpsStaff || isAdmin || isIGStaff || isDshOpsStaff;
  const canSeeMetrics = isAdmin || isIGStaff;

  const contractsEnabled = process.env.NEXT_PUBLIC_ENABLE_CONTRACT_PAGE === "true";

  return (
    <aside className={styles.sidebar}>
      <nav aria-label="Main navigation">
        <MenuSection>
          <NavItem href="/" icon={<HomeIcon />} title="Home" />
          <NavItem href="/profile" icon={<AvatarIcon />} title="Profile" />
        </MenuSection>

        {canSeeStudies && (
          <>
            <MenuDivider />
            <MenuSection>
              <MenuHeading className={styles["ig-heading"]}>Info Governance</MenuHeading>
              <NavItem href="/studies" icon={<FolderIcon />} title="Studies" />
              <NavItem href="/assets" icon={<PackageIcon />} title="Assets" />
              {contractsEnabled && <NavItem href="/contracts" icon={<PaperclipIcon />} title="Contracts" />}
              {canSeePeople && <NavItem href="/people" icon={<UsersIcon />} title="People" />}

              {canSeeMetrics && <NavItem href="/metrics" icon={<MetricsIcon />} title="Metrics" />}
            </MenuSection>
          </>
        )}

        <MenuDivider />
        <MenuSection>
          {canSeeProjects && (
            <>
              <NavItem href="/projects" icon={<FileIcon />} title="Projects" />
              <MenuDivider />
            </>
          )}
        </MenuSection>

        <MenuSection>
          <MenuHeading>Help</MenuHeading>
          <NavItem href="/glossary" icon={<GlossaryIcon />} title="Glossary" />
        </MenuSection>
        <MenuDivider />
        <MenuSection>
          <a href={logoutUrl}>
            <SecondaryMenuItem icon={<LogoutIcon size={iconSizeSmall} />}>Log out</SecondaryMenuItem>
          </a>
        </MenuSection>
      </nav>
    </aside>
  );
}
