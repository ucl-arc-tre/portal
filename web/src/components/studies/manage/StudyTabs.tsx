import { Asset, Contract, Project } from "@/openapi";
import { calculateExpiryUrgency } from "../../shared/exports";
import TabCollection from "@/components/ui/TabCollection";

type StudyTabsProps = {
  tab: "study" | "assets" | "contracts" | "projects";
  assets: Asset[];
  contracts: Contract[];
  projects: Project[];
  ownerIsNotStaff: boolean;
  isStudyClosed: boolean;
};

export default function StudyTabs(props: StudyTabsProps) {
  const { tab, assets, contracts, projects, ownerIsNotStaff, isStudyClosed } = props;
  // Expiry flags are hidden for closed studies
  const assetsNeedAttention = assets.some((asset) => {
    if (asset.requires_contract && asset.contract_ids.length === 0) return true;
    if (!isStudyClosed && asset.status === "active" && asset.expires_at) {
      const urgency = calculateExpiryUrgency(new Date(asset.expires_at));
      if (urgency !== null && urgency.level !== "low") return true;
    }
    return false;
  });

  const contractsNeedAttention = contracts.some((contract) => {
    const urgency =
      !isStudyClosed && contract.status === "active" && contract.expiry_date
        ? calculateExpiryUrgency(new Date(contract.expiry_date))
        : null;
    return urgency !== null && urgency.level !== "low";
  });

  return (
    <TabCollection
      tabs={[
        { name: "study", label: "Study Overview", needsAttention: ownerIsNotStaff },
        { name: "assets", needsAttention: assetsNeedAttention, count: assets.length },
        { name: "contracts", needsAttention: contractsNeedAttention, count: contracts.length },
        { name: "projects", count: projects.length },
      ]}
      defaultTab={tab}
    />
  );
}
