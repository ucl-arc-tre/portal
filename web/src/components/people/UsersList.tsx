import { UserData } from "@/openapi";
import styles from "./UsersList.module.css";
import Card from "../ui/Card";
import Badge from "../ui/Badge";
import { formatTime, getHumanReadableTrainingKind } from "../shared/exports";
import { CheckIcon, XIcon } from "../ui/uikitExports";

type Props = {
  users: UserData[];
};

function nonEmpty(chosenName: string | undefined) {
  return chosenName && chosenName !== "";
}

export default function UsersList(props: Props) {
  const { users } = props;
  return (
    <div className={styles["list"]}>
      {users.slice().map((user) => {
        const trainingRecords = user.training_record.training_records;
        return (
          <Card
            key={user.user.id}
            title={nonEmpty(user.chosen_name) ? user.chosen_name! : user.user.username}
            manageUrl={`/people/manage?userId=${user.user.id}`}
            headerContent={
              <div className={styles.badges}>
                {user.roles.includes("staff") && (
                  <Badge className={styles["staff-badge"]} cy="staff">
                    <span>Staff</span>
                  </Badge>
                )}
                {user.roles.includes("approved-researcher") && (
                  <Badge className={styles["approved-researcher-badge"]} cy="approved-researcher">
                    <span>{"Approved Researcher"}</span>
                  </Badge>
                )}
              </div>
            }
          >
            {user.user.username}
            <div className={styles.training} data-cy="user-training">
              {trainingRecords.length === 0 ? (
                <small>No training</small>
              ) : (
                trainingRecords.map((training) => (
                  <small key={`${training.kind}-${training.completed_at}`}>
                    <span className={training.is_valid ? styles["training-valid"] : styles["training-invalid"]}>
                      {training.is_valid ? <CheckIcon /> : <XIcon />}
                    </span>
                    {getHumanReadableTrainingKind(training.kind)}
                    {training.completed_at && ` – completed ${formatTime(training.completed_at)}`}
                    {!training.is_valid && " (expired)"}
                  </small>
                ))
              )}
            </div>
          </Card>
        );
      })}
    </div>
  );
}
