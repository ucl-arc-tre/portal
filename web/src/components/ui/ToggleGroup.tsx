import dynamic from "next/dynamic";

type ToggleGroupOption = {
  value: string;
  label: string;
};

export type ToggleGroupProps = {
  options: ToggleGroupOption[];
  value: string;
  onValueChange: (value: string) => void;
  ariaLabel: string;
  testId?: string;
  className?: string;
};

const ToggleGroupClient = dynamic(() => import("./ToggleGroupClient"), {
  ssr: false,
});

export default function ToggleGroup(props: ToggleGroupProps) {
  return <ToggleGroupClient {...props} />;
}
