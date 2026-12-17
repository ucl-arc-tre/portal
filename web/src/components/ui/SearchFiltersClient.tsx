import { useState } from "react";
import { Field, Filters, Input, Label } from "uikit-react-public";
import styles from "./SearchToolbar.module.css";
import { ExpiryFilter, SortOrder, TrainingStatusFilter } from "@/openapi";
import type { SearchFiltersProps } from "./SearchToolbar";

const EXPIRY_LABELS: Record<ExpiryFilter, string> = {
  expired: "Expired",
  expiring: "Expiring within 90 days",
};

const SORT_LABELS: Record<SortOrder, string> = {
  newest: "Newest first",
  oldest: "Oldest first",
};

const TRAINING_LABELS: Record<TrainingStatusFilter, string> = {
  valid: "Valid",
  expiring: "Expiring within 90 days",
  expired: "Expired",
  none: "No training",
};

const BOOLEAN_VALUES = [true, false];

const APPROVED_RESEARCHER_LABELS = {
  true: "Approved researcher",
  false: "Not approved researcher",
};

const STAFF_LABELS = {
  true: "Staff",
  false: "Not staff",
};

// Dates are YYYY-MM-DD strings, parsed as local midnight for display
function formatShortDate(value: string): string {
  return new Date(`${value}T00:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

function dateRangeLabel(label: string, dateFrom?: string, dateTo?: string): string {
  if (dateFrom && dateTo) return `${label}: ${formatShortDate(dateFrom)} – ${formatShortDate(dateTo)}`;
  if (dateFrom) return `${label}: from ${formatShortDate(dateFrom)}`;
  if (dateTo) return `${label}: until ${formatShortDate(dateTo)}`;
  return label;
}

// Client only: loaded via dynamic() in SearchToolbar.tsx so the uikit Filters and its
// subcomponents come from a single import. Quick filters apply immediately, the date range
// is edited as a draft and applied with the Apply button so typing a date doesn't refetch
export default function SearchFiltersClient({
  state,
  onChange,
  expiryFilter,
  sort,
  dateRange,
  trainingFilter,
  approvedResearcherFilter,
  staffFilter,
}: SearchFiltersProps) {
  const dateApplied = !!(state.dateFrom || state.dateTo);
  const appliedCount = [
    state.expiry,
    state.sort,
    dateApplied,
    state.training,
    state.approvedResearcher !== undefined,
    state.staff !== undefined,
  ].filter(Boolean).length;

  const [draftFrom, setDraftFrom] = useState(state.dateFrom);
  const [draftTo, setDraftTo] = useState(state.dateTo);
  const [dateInputsKey, setDateInputsKey] = useState(0); // remounts the uncontrolled inputs when cleared
  const draftChanged = draftFrom !== state.dateFrom || draftTo !== state.dateTo;

  const resetDraft = () => {
    setDraftFrom(state.dateFrom);
    setDraftTo(state.dateTo);
  };
  const applyDraft = () => {
    if (draftChanged) onChange({ dateFrom: draftFrom, dateTo: draftTo });
  };
  const clearDraft = () => {
    setDraftFrom(undefined);
    setDraftTo(undefined);
    setDateInputsKey((key) => key + 1);
  };
  const clearDates = () => {
    clearDraft();
    onChange({ dateFrom: undefined, dateTo: undefined });
  };

  const resetAll = () => {
    clearDraft();
    onChange({
      expiry: undefined,
      sort: undefined,
      dateFrom: undefined,
      dateTo: undefined,
      training: undefined,
      approvedResearcher: undefined,
      staff: undefined,
    });
  };

  return (
    <Filters
      appliedCount={appliedCount}
      onReset={appliedCount > 0 ? resetAll : undefined}
      onApply={applyDraft}
      applyLabel="Show results"
      testId="search-filters"
    >
      {expiryFilter && (
        <Filters.Filter
          label={state.expiry ? `Expiry: ${EXPIRY_LABELS[state.expiry]}` : "Expiry"}
          onClear={state.expiry ? () => onChange({ expiry: undefined }) : undefined}
          testId="search-filter-expiry"
          quickFilters={(Object.keys(EXPIRY_LABELS) as ExpiryFilter[]).map((value) => (
            <Filters.QuickFilter
              key={value}
              selected={state.expiry === value}
              onClick={() => onChange({ expiry: state.expiry === value ? undefined : value })}
            >
              {EXPIRY_LABELS[value]}
            </Filters.QuickFilter>
          ))}
        />
      )}

      {trainingFilter && (
        <Filters.Filter
          label={state.training ? `Training: ${TRAINING_LABELS[state.training]}` : "Training"}
          onClear={state.training ? () => onChange({ training: undefined }) : undefined}
          testId="search-filter-training"
          quickFilters={(Object.keys(TRAINING_LABELS) as TrainingStatusFilter[]).map((value) => (
            <Filters.QuickFilter
              key={value}
              selected={state.training === value}
              onClick={() => onChange({ training: state.training === value ? undefined : value })}
            >
              {TRAINING_LABELS[value]}
            </Filters.QuickFilter>
          ))}
        >
          <Field.HelperText>Based on the most recently completed training</Field.HelperText>
        </Filters.Filter>
      )}

      {approvedResearcherFilter && (
        <Filters.Filter
          label={
            state.approvedResearcher !== undefined
              ? APPROVED_RESEARCHER_LABELS[`${state.approvedResearcher}`]
              : "Approved researcher"
          }
          onClear={
            state.approvedResearcher !== undefined ? () => onChange({ approvedResearcher: undefined }) : undefined
          }
          testId="search-filter-approved-researcher"
          quickFilters={BOOLEAN_VALUES.map((value) => (
            <Filters.QuickFilter
              key={`${value}`}
              selected={state.approvedResearcher === value}
              onClick={() => onChange({ approvedResearcher: state.approvedResearcher === value ? undefined : value })}
            >
              {APPROVED_RESEARCHER_LABELS[`${value}`]}
            </Filters.QuickFilter>
          ))}
        />
      )}

      {staffFilter && (
        <Filters.Filter
          label={state.staff !== undefined ? STAFF_LABELS[`${state.staff}`] : "Staff"}
          onClear={state.staff !== undefined ? () => onChange({ staff: undefined }) : undefined}
          testId="search-filter-staff"
          quickFilters={BOOLEAN_VALUES.map((value) => (
            <Filters.QuickFilter
              key={`${value}`}
              selected={state.staff === value}
              onClick={() => onChange({ staff: state.staff === value ? undefined : value })}
            >
              {STAFF_LABELS[`${value}`]}
            </Filters.QuickFilter>
          ))}
        />
      )}

      {dateRange && (
        <Filters.Filter
          label={dateRangeLabel(dateRange.label, state.dateFrom, state.dateTo)}
          onClear={dateApplied || draftFrom || draftTo ? clearDates : undefined}
          onOpenChange={(open) => open && resetDraft()}
          onApply={applyDraft}
          applyDisabled={!draftChanged}
          testId="search-filter-date"
        >
          {/* Uncontrolled date inputs so partially typed dates aren't overwritten while typing */}
          <div className={styles["date-range"]} key={dateInputsKey}>
            <div>
              <Label htmlFor="search-filter-date-from">From</Label>
              <Input
                id="search-filter-date-from"
                type="date"
                defaultValue={draftFrom}
                max={draftTo}
                onChange={(event) => setDraftFrom(event.target.value || undefined)}
              />
            </div>
            <div>
              <Label htmlFor="search-filter-date-to">To</Label>
              <Input
                id="search-filter-date-to"
                type="date"
                defaultValue={draftTo}
                min={draftFrom}
                onChange={(event) => setDraftTo(event.target.value || undefined)}
              />
            </div>
          </div>
        </Filters.Filter>
      )}

      {sort && (
        <Filters.Filter
          label={state.sort ? `Sort: ${SORT_LABELS[state.sort]}` : "Sort"}
          onClear={state.sort ? () => onChange({ sort: undefined }) : undefined}
          testId="search-filter-sort"
          quickFilters={(Object.keys(SORT_LABELS) as SortOrder[]).map((value) => (
            <Filters.QuickFilter
              key={value}
              selected={state.sort === value}
              onClick={() => onChange({ sort: state.sort === value ? undefined : value })}
            >
              {SORT_LABELS[value]}
            </Filters.QuickFilter>
          ))}
        >
          <Field.HelperText>Sorted by created date</Field.HelperText>
        </Filters.Filter>
      )}
    </Filters>
  );
}
