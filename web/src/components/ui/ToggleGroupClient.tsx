import { ToggleGroup as UCLToggleGroup } from "uikit-react-public";
import type { ToggleGroupProps } from "./ToggleGroup";

// Client only: loaded via dynamic() in ToggleGroup.tsx. The uikit ToggleGroup identifies its
// items by component type, so the items must not be wrapped individually with dynamic()
export default function ToggleGroupClient({
  options,
  value,
  onValueChange,
  ariaLabel,
  testId,
  className,
}: ToggleGroupProps) {
  return (
    <UCLToggleGroup
      value={value}
      onValueChange={onValueChange}
      aria-label={ariaLabel}
      testId={testId}
      className={className}
    >
      {options.map((option) => (
        <UCLToggleGroup.Item key={option.value} value={option.value} label={option.label} />
      ))}
    </UCLToggleGroup>
  );
}
