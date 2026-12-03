/// <reference types="cypress" />

import { login } from "./auth";
import type { Notification } from "@/openapi";

declare global {
  // eslint-disable-next-line @typescript-eslint/no-namespace
  namespace Cypress {
    interface Chainable {
      /** Create a study with an asset and submit it for review as the current approved researcher. */
      createStudyForReview(studyTitle: string, assetTitle: string): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as an admin
       * @example cy.loginAsAdmin()
       */
      loginAsAdmin(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a base user
       * @example cy.loginAsBase()
       */
      loginAsBase(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a staff user
       * @example cy.loginAsStaff()
       */
      loginAsStaff(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a staff2 user
       * @example cy.loginAsStaff()
       */
      loginAsStaff2(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a IG operations user
       * @example cy.loginAsIGOps()
       */
      loginAsIGOps(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a IG operations user
       * @example cy.loginAsIGOps()
       */
      loginAsIGAdmin(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a TRE operations user
       * @example cy.loginAsTREOps()
       */
      loginAsTREOps(): Chainable<JQuery<HTMLElement>>;

      /**
       * Custom command to login as a DSH operations user
       * @example cy.loginAsDSHOps()
       */
      loginAsDSHOps(): Chainable<JQuery<HTMLElement>>;

      // Auth fixture commands
      /**
       * Mock auth response to return base user role only
       * @example cy.mockAuthAsBaseUser()
       */
      mockAuthAsBaseUser(): Chainable<any>;

      /**
       * Mock auth response to return base and admin roles
       * @example cy.mockAuthAsBaseAdmin()
       */
      mockAuthAsAdminBase(): Chainable<any>;

      /**
       * Mock auth response to return base and approved researcher roles
       * @example cy.mockAuthAsBaseStaffApprovedResearcher()
       */
      mockAuthAsBaseStaffApprovedResearcher(): Chainable<any>;

      /**
       * Mock auth response to return admin and approved researcher roles
       * @example cy.mockAuthAsIGOpsStaffApprovedResearcher()
       */
      mockAuthAsIGOpsStaffApprovedResearcher(): Chainable<any>;

      /**
       * Mock auth response to return base and approved researcher roles with staff status
       * @example cy.mockAuthAsBaseNonStaffApprovedResearcher()
       */
      mockAuthAsBaseNonStaffApprovedResearcher(): Chainable<any>;

      /**
       * Mock auth response to return base and information asset owner roles with staff status
       * @example cy.mockAuthAsBaseInformationAssetOwner()
       */
      mockAuthAsBaseInformationAssetOwner(): Chainable<any>;

      /**
       * Mock auth response to return all roles required for study ownership
       * @example cy.mockAuthAsStudyOwner()
       */
      mockAuthAsStudyOwner(): Chainable<any>;

      /**
       * Mock auth response to return tre-ops-staff role without staff status
       * @example cy.mockAuthAsBaseInformationAssetOwner()
       */
      mockAuthAsTreOpsStaff(): Chainable<any>;

      // Profile fixture commands
      /**
       * Mock profile chosen name endpoint
       * @param chosenName - The chosen name to return, empty string for no name, undefined for empty response
       * @example cy.mockProfileChosenName("Test User")
       * @example cy.mockProfileChosenName("") // no chosen name set
       */
      mockProfileChosenName(chosenName?: string): Chainable<any>;

      /**
       * Mock profile agreements endpoint
       * @param hasApprovedResearcher - Whether user has confirmed approved researcher agreement
       * @example cy.mockProfileAgreements(true)
       * @example cy.mockProfileAgreements(false)
       */
      mockProfileAgreements(hasApprovedResearcher: boolean): Chainable<any>;

      /**
       * Mock profile training endpoint
       * @param isValid - Whether the NHSD training is valid
       * @param completedAt - Optional completion date (only used if isValid is true)
       * @example cy.mockProfileTraining(false)
       * @example cy.mockProfileTraining(true, "2024-01-01T00:00:00Z")
       */
      mockProfileTraining(isValid: boolean, completedAt?: string): Chainable<any>;

      /**
       * Mock inviting external user
       * @param email - The email address to invite
       * @example cy.mockInviteExternalResearcher("hello@example.com")
       */
      mockInviteExternalResearcher(email: string): Chainable<any>;

      /**
       * Mock studies list to be empty
       * @example cy.mockStudiesEmpty()
       */
      mockStudiesEmpty(): Chainable<any>;

      /**
       * Mock studies list with a new study
       * @example cy.mockStudiesWithNewStudy()
       */
      mockStudiesWithNewStudy(): Chainable<any>;

      /**
       * Mock individual study access for testing
       * @example cy.mockStudyAccess()
       */
      mockStudyAccess(): Chainable<any>;

      /**
       * Mock individual asset access for testing
       * @example cy.mockAssetAccess()
       */
      mockAssetAccess(): Chainable<any>;

      /**
       * Mock individual contract access via asset for testing
       * @example cy.mockAssetContractAccess()
       */
      mockAssetContractAccess(): Chainable<any>;

      /**
       * Mock individual contract access via asset for testing
       * @example cy.mockStudyContractAccess()
       */
      mockStudyContractAccess(): Chainable<any>;

      /**
       * Mock successful study creation
       * @example cy.mockStudyCreation()
       */
      mockStudyCreation(): Chainable<any>;

      /**
       * Mock successful study update
       * @example cy.mockStudyUpdate()
       */
      mockStudyUpdate(): Chainable<any>;

      // Wait commands for fixtures
      /**
       * Wait for the mocked auth request to complete
       * @example cy.waitForAuth()
       */
      waitForAuth(): Chainable<any>;

      /**
       * Wait for the mocked chosen name request to complete
       * @example cy.waitForChosenName()
       */
      waitForChosenName(): Chainable<any>;

      /**
       * Wait for the mocked profile agreements request to complete
       * @example cy.waitForAgreements()
       */
      waitForAgreements(): Chainable<any>;

      /**
       * Wait for the mocked profile training request to complete
       * @example cy.waitForTraining()
       */
      waitForTraining(): Chainable<any>;

      /**
       * Wait for all profile-related requests to complete
       * @example cy.waitForProfileData()
       */
      waitForProfileData(): Chainable<any>;

      /**
       * Wait for the mocked studies request to complete
       * @example cy.waitForStudies()
       */
      waitForStudies(): Chainable<any>;

      /**
       * Wait for the mocked study creation request to complete
       * @example cy.waitForStudyCreation()
       */
      waitForStudyCreation(): Chainable<any>;

      /**
       * Mock empty assets list for a study
       * @example cy.mockInformationAssetsEmpty()
       */
      mockInformationAssetsEmpty(): Chainable<any>;

      /**
       * Mock assets list with sample assets
       * @example cy.mockInformationAssetsWithSample()
       */
      mockInformationAssetsWithSample(): Chainable<any>;

      /**
       * Mock assets list with sample assets that don't require contracts
       * @example cy.mockInformationAssetsWithSampleNoContracts()
       */
      mockInformationAssetsWithSampleNoContracts(): Chainable<any>;

      /**
       * Mock successful asset creation
       * @example cy.mockAssetCreation()
       */
      mockAssetCreation(): Chainable<any>;

      /**
       * Wait for the mocked assets request to complete
       * @example cy.waitForAssets()
       */
      waitForAssets(): Chainable<any>;

      /**
       * Wait for the mocked asset creation request to complete
       * @example cy.waitForAssetCreation()
       */
      waitForAssetCreation(): Chainable<any>;

      /**
       * Mock study agreement text
       * @example cy.mockStudyAgreementText()
       */
      mockStudyAgreementText(): Chainable<any>;

      /**
       * Mock empty study agreements for user
       * @example cy.mockStudyAgreementsEmpty()
       */
      mockStudyAgreementsEmpty(): Chainable<any>;

      /**
       * Mock confirmed study agreements for user
       * @example cy.mockStudyAgreementsConfirmed()
       */
      mockStudyAgreementsConfirmed(): Chainable<any>;

      /**
       * Mock successful study agreement confirmation
       * @example cy.mockStudyAgreementConfirmation()
       */
      mockStudyAgreementConfirmation(): Chainable<any>;

      /**
       * Mock empty contracts list for a study
       * @example cy.mockContractsEmpty()
       */
      mockStudyContractsEmpty(): Chainable<any>;

      /**
       * Mock empty feedback history for a study
       * @example cy.mockStudyFeedbackEmpty()
       */
      mockStudyFeedbackEmpty(): Chainable<any>;

      /**
       * Mock empty contracts list for an asset
       * @example cy.mockContractsEmpty()
       */
      mockAssetContractsEmpty(): Chainable<any>;

      /**
       * Mock study contracts list with sample contracts
       * @example cy.mockStudyContractsWithSample()
       */
      mockStudyContractsWithSample(): Chainable<any>;

      /**
       * Mock successful contract upload
       * @example cy.mockContractUpload()
       */
      mockContractUpload(): Chainable<any>;

      /**
       * Mock contract download
       * @example cy.mockContractDownload()
       */
      mockContractDownload(): Chainable<any>;

      /**
       * Mock contract edit
       * @example cy.mockContractEdit()
       */
      mockContractEdit(): Chainable<any>;

      /**
       * Mock empty projects list
       * @example cy.mockProjectsEmpty()
       */
      mockProjectsEmpty(): Chainable<any>;

      /**
       * Mock TRE project with Incomplete status
       * @example cy.mockProjectTreIncomplete()
       */
      mockProjectTreIncomplete(): Chainable<any>;

      /**
       * Mock studies list with an approved study
       * @example cy.mockStudiesWithApprovedStudy()
       */
      mockStudiesWithApprovedStudy(): Chainable<any>;

      /**
       * Mock environments list with TRE environment
       * @example cy.mockEnvironmentsTre()
       */
      mockEnvironmentsTre(): Chainable<any>;

      /**
       * Mock notifications
       */
      mockNotifications(notifications: Notification[]): Chainable<any>;

      /**
       * Fetch the logged-in user's notifications with the specified kind/title
       * @example cy.fetchNotificationsMatching("user-name-change-request", "requested a name change")
       */
      fetchNotificationsMatching(kind: string, titleIncludes: string): Chainable<Notification[]>;

      /**
       * Mock finding and deleting a read complete-profile notification.
       * @example cy.mockClearCompleteProfileNotification()
       */
      mockClearCompleteProfileNotification(): Chainable<any>;

      /**
       * Run accessibility check with axe-core (injects axe and checks for critical/serious violations)
       * @param selector - Optional selector to check specific element (defaults to entire page)
       * @example cy.checkAccessibility()
       * @example cy.checkAccessibility('[data-cy="profile-form"]')
       */
      checkAccessibility(selector?: string): Chainable<any>;

      /**
       * Visit the profile page and become an approved researcher
       * @example cy.becomeApprovedResearcher()
       */
      becomeApprovedResearcher(): Chainable<any>;
    }
  }
}

const sessionOptions: Cypress.SessionOptions = {
  // Cache post-login browser state across the whole run, rather than just within each spec,
  // so we don't need to repeat Entra logins too much
  cacheAcrossSpecs: true,
  // automatically re-run the full login if the session is not valid
  validate() {
    cy.request({ url: "/web/api/v0/auth", failOnStatusCode: false }).its("status").should("eq", 200);
  },
};

Cypress.Commands.add("loginAsAdmin", () => {
  // See: https://docs.cypress.io/app/guides/authentication-testing/azure-active-directory-authentication
  cy.env(["botAdminUsername", "botAdminPassword"]).then(({ botAdminUsername, botAdminPassword }) => {
    cy.session(
      `login-admin`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID Admin Login",
          message: [`🔐 Authenticating admin`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botAdminUsername, botAdminPassword);

        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsBase", () => {
  cy.env(["botBaseUsername", "botBasePassword"]).then(({ botBaseUsername, botBasePassword }) => {
    cy.session(
      `login-base`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID Base user Login",
          message: [`🔐 Authenticating base user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botBaseUsername, botBasePassword);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsStaff", () => {
  cy.env(["botStaffUsername", "botStaffPassword"]).then(({ botStaffUsername, botStaffPassword }) => {
    cy.session(
      `login-staff`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID staff user Login",
          message: [`🔐 Authenticating staff user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botStaffUsername, botStaffPassword);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsStaff2", () => {
  cy.env(["botStaff2Username", "botStaff2Password"]).then(({ botStaff2Username, botStaff2Password }) => {
    cy.session(
      `login-staff2`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID staff2 user Login",
          message: [`🔐 Authenticating staff2 user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botStaff2Username, botStaff2Password);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsIGOps", () => {
  cy.env(["botIGUsername", "botIGPassword"]).then(({ botIGUsername, botIGPassword }) => {
    cy.session(
      `login-ig-ops`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID IG operations user Login",
          message: [`🔐 Authenticating IG user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botIGUsername, botIGPassword);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsIGAdmin", () => {
  cy.env(["botIGAdminUsername", "botIGAdminPassword"]).then(({ botIGAdminUsername, botIGAdminPassword }) => {
    cy.session(
      `login-ig-admin`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID IG admin user Login",
          message: [`🔐 Authenticating IG user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botIGAdminUsername, botIGAdminPassword);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsTREOps", () => {
  cy.env(["botTREUsername", "botTREPassword"]).then(({ botTREUsername, botTREPassword }) => {
    cy.session(
      `login-tre-ops`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID TRE operations user Login",
          message: [`🔐 Authenticating TRE ops user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botTREUsername, botTREPassword);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

Cypress.Commands.add("loginAsDSHOps", () => {
  cy.env(["botDSHUsername", "botDSHPassword"]).then(({ botDSHUsername, botDSHPassword }) => {
    cy.session(
      `login-dsh-ops`,
      () => {
        const log = Cypress.log({
          displayName: "Entra ID DSH operations user Login",
          message: [`🔐 Authenticating DSH ops user`],
          autoEnd: false,
        });

        log.snapshot("before");
        login(botDSHUsername, botDSHPassword);
        log.snapshot("after");
        log.end();
      },
      sessionOptions
    );
  });
});

// Auth fixture commands
Cypress.Commands.add("mockAuthAsBaseUser", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-base-user.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsBaseStaffApprovedResearcher", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-base-staff-approved-researcher.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsAdminBase", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-admin-base.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsIGOpsStaffApprovedResearcher", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-ig-ops-staff-approved-researcher.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsBaseNonStaffApprovedResearcher", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-base-non-staff-approved-researcher.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsBaseInformationAssetOwner", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-base-information-asset-owner.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsStudyOwner", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-study-owner.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockAuthAsTreOpsStaff", () => {
  cy.intercept("GET", "/web/api/v0/auth", {
    fixture: "auth-tre-ops-staff.json",
  }).as("getAuth");
});

Cypress.Commands.add("mockProfileChosenName", (chosenName?: string) => {
  const body = chosenName === undefined ? {} : { chosen_name: chosenName };
  cy.intercept("GET", "/web/api/v0/profile", {
    statusCode: 200,
    body,
  }).as("getChosenName");
});

Cypress.Commands.add("fetchNotificationsMatching", (kind: string, titleIncludes: string) => {
  return cy
    .request<Notification[]>("/web/api/v0/notifications")
    .its("body")
    .then((notifications) => {
      const notifsMatching = notifications.filter((n) => n.kind === kind && n.title.includes(titleIncludes));
      return notifsMatching;
    });
});

Cypress.Commands.add("mockNotifications", (notifications: Notification[]) => {
  cy.intercept("GET", "/web/api/v0/notifications", {
    statusCode: 200,
    body: notifications,
  }).as("getNotifications");
});

Cypress.Commands.add("mockClearCompleteProfileNotification", () => {
  const notificationId = "00000000-0000-0000-0000-000000000001";

  cy.intercept("GET", "/web/api/v0/notifications", {
    statusCode: 200,
    body: [
      {
        id: notificationId,
        title: "Complete your profile",
        kind: "complete-profile",
        read: true,
      },
    ],
  }).as("getCompleteProfileNotification");

  cy.intercept("DELETE", `/web/api/v0/notifications/${notificationId}`, { statusCode: 200 }).as(
    "clearCompleteProfileNotification"
  );
});

Cypress.Commands.add("mockProfileAgreements", (hasApprovedResearcher: boolean) => {
  const confirmedAgreements = hasApprovedResearcher
    ? [
        {
          agreement_type: "approved-researcher",
          confirmed_at: "2024-01-01T00:00:00Z",
        },
      ]
    : [];

  cy.intercept("GET", "/web/api/v0/profile/agreements", {
    statusCode: 200,
    body: {
      confirmed_agreements: confirmedAgreements,
    },
  }).as("getAgreements");
});

Cypress.Commands.add("mockProfileTraining", (isValid: boolean, completedAt?: string) => {
  const trainingRecord: any = {
    kind: "training_kind_nhsd",
    is_valid: isValid,
  };

  if (isValid && completedAt) {
    trainingRecord.completed_at = completedAt;
  }

  cy.intercept("GET", "/web/api/v0/profile/training", {
    statusCode: 200,
    body: {
      training_records: [trainingRecord],
    },
  }).as("getTraining");
});

Cypress.Commands.add("mockInviteExternalResearcher", (email: string) => {
  const body = { email: email };
  cy.intercept("POST", "/web/api/v0/users/invite", {
    statusCode: 204,
    body,
  }).as("postUserIvite");
});

Cypress.Commands.add("checkAccessibility", (selector?: string) => {
  cy.injectAxe();
  cy.checkA11y(selector, {
    includedImpacts: ["critical", "serious"],
  });
});

// Wait commands for fixtures
Cypress.Commands.add("waitForAuth", () => {
  cy.wait("@getAuth");
});

Cypress.Commands.add("waitForChosenName", () => {
  cy.wait("@getChosenName");
});

Cypress.Commands.add("waitForAgreements", () => {
  cy.wait("@getAgreements");
});

Cypress.Commands.add("waitForTraining", () => {
  cy.wait("@getTraining");
});

Cypress.Commands.add("waitForProfileData", () => {
  cy.wait("@getChosenName");
  cy.wait("@getAgreements");
  cy.wait("@getTraining");
});

// Studies fixture commands
Cypress.Commands.add("mockStudiesEmpty", () => {
  cy.intercept("GET", "/web/api/v0/studies*", {
    fixture: "studies-empty.json",
  }).as("getStudiesEmpty");
});

Cypress.Commands.add("mockStudiesWithNewStudy", () => {
  cy.intercept("GET", "/web/api/v0/studies", {
    fixture: "studies-with-new-study.json",
  }).as("getStudiesWithNew");
});

Cypress.Commands.add("mockStudyAccess", () => {
  cy.intercept("GET", "/web/api/v0/studies/123456789", {
    body: {
      id: "123456789",
      title: "My New Test Study",
      description: null,
      owner_user_id: "123456789",
      owner_username: "testuser",
      additional_study_admin_usernames: [],
      data_controller_organisation: "UCL",
      approval_status: "Incomplete",
      created_at: "2024-01-01T10:00:00Z",
      updated_at: "2024-01-01T10:00:00Z",
    },
  }).as("getStudyById");
});

Cypress.Commands.add("mockAssetAccess", () => {
  cy.intercept("GET", "/web/api/v0/studies/123456789/assets/asset-123", {
    body: {
      id: "asset-123",
      creator_user_id: "user-123",
      study_id: "123456789",
      title: "Sample Asset Title 1",
      description: "Sample Asset Description 1",
      classification_impact: "confidential",
      protection: "pseudonymisation",
      legal_basis: "consent",
      format: "electronic",
      expires_at: "2025-12-31",
      locations: ["ucl_rcs", "ucl_data_safe_haven"],
      requires_contract: true,
      has_dspt: true,
      stored_outside_uk_eea: false,
      status: "active",
      created_at: "2024-01-01T10:00:00Z",
      updated_at: "2024-01-01T10:00:00Z",
    },
  }).as("getAssetById");
});

Cypress.Commands.add("mockAssetContractAccess", () => {
  cy.intercept("GET", "/web/api/v0/studies/123456789/assets/asset-123/contracts", {
    body: [
      {
        asset_ids: ["asset-123"],
        created_at: "2026-02-13T15:59:21Z",
        expiry_date: "2026-02-26",
        retention_end_date: "2034-01-01",
        filename: "sample-contract.pdf",
        id: "contract-2",
        start_date: "2026-02-22",
        status: "active",
        study_id: "123456789",
        third_party_name: "Sample Third Party",
        updated_at: "2026-02-13T15:59:21Z",
      },
    ],
  }).as("getContractsForAsset");
});
Cypress.Commands.add("mockStudyContractAccess", () => {
  cy.intercept("GET", "/web/api/v0/studies/123456789/contracts", {
    body: [
      {
        asset_ids: ["asset-123"],
        created_at: "2026-02-13T15:59:21Z",
        expiry_date: "2026-02-26",
        retention_end_date: "2026-01-01",
        filename: "sample-contract.pdf",
        id: "contract-1",
        start_date: "2026-02-22",
        status: "active",
        study_id: "123456789",
        third_party_name: "Sample Third Party",
        updated_at: "2026-02-13T15:59:21Z",
      },
    ],
  }).as("getContractsForStudy");
});

Cypress.Commands.add("mockStudyCreation", () => {
  cy.intercept("POST", "/web/api/v0/studies", {
    statusCode: 201,
  }).as("createStudy");
});

Cypress.Commands.add("mockStudyUpdate", () => {
  cy.intercept("PUT", "/web/api/v0/studies/*", {
    statusCode: 200,
  }).as("updateStudy");
});

// Wait commands for studies
Cypress.Commands.add("waitForStudies", () => {
  cy.wait(["@getStudiesEmpty", "@getStudiesWithNew"]);
});

Cypress.Commands.add("waitForStudyCreation", () => {
  cy.wait("@createStudy");
});

// Asset fixture commands
Cypress.Commands.add("mockInformationAssetsEmpty", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/assets", {
    fixture: "assets-empty.json",
  }).as("getAssetsEmpty");
});

Cypress.Commands.add("mockInformationAssetsWithSample", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/assets", {
    fixture: "assets-with-sample.json",
  }).as("getAssetsWithSample");
});

Cypress.Commands.add("mockInformationAssetsWithSampleNoContracts", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/assets", {
    fixture: "assets-with-sample-no-contracts.json",
  }).as("getAssetsWithSampleNoContracts");
});

Cypress.Commands.add("mockAssetCreation", () => {
  cy.intercept("POST", "/web/api/v0/studies/*/assets", {
    statusCode: 201,
  }).as("createAsset");
});

// Wait commands for assets
Cypress.Commands.add("waitForAssets", () => {
  cy.wait(["@getAssetsEmpty", "@getAssetsWithSample"]);
});

Cypress.Commands.add("waitForAssetCreation", () => {
  cy.wait("@createAsset");
});

// Study agreement fixture commands
Cypress.Commands.add("mockStudyAgreementText", () => {
  cy.intercept("GET", "/web/api/v0/agreements/study-owner", {
    fixture: "study-agreement-text.json",
  }).as("getStudyAgreementText");
});

Cypress.Commands.add("mockStudyAgreementsEmpty", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/agreements", {
    fixture: "study-agreements-empty.json",
  }).as("getStudyAgreementsEmpty");
});

Cypress.Commands.add("mockStudyAgreementsConfirmed", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/agreements", {
    fixture: "study-agreements-confirmed.json",
  }).as("getStudyAgreementsConfirmed");
});

Cypress.Commands.add("mockStudyAgreementConfirmation", () => {
  cy.intercept("POST", "/web/api/v0/studies/*/agreements", {
    statusCode: 200,
  }).as("confirmStudyAgreement");
});

Cypress.Commands.add("mockStudyContractsEmpty", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/contracts", {
    fixture: "contracts-empty.json",
  }).as("getStudyContractsEmpty");
});
Cypress.Commands.add("mockStudyFeedbackEmpty", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/feedback", {
    fixture: "study-feedback-empty.json",
  }).as("getStudyFeedbackEmpty");
});
Cypress.Commands.add("mockAssetContractsEmpty", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/assets/*/contracts", {
    fixture: "contracts-empty.json",
  }).as("getAssetContractsEmpty");
});

Cypress.Commands.add("mockStudyContractsWithSample", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/contracts", {
    fixture: "contracts-with-sample.json",
  }).as("getStudyContractsWithSample");
});

Cypress.Commands.add("mockContractUpload", () => {
  cy.intercept("POST", "/web/api/v0/studies/*/contracts/upload", {
    statusCode: 204,
  }).as("uploadContract");
});

Cypress.Commands.add("mockContractDownload", () => {
  cy.intercept("GET", "/web/api/v0/studies/*/contracts/*/download", {
    fixture: "valid_nhsd_certificate.pdf", // mocking with an available sample PDF for now, can add a sample contract PDF later
  }).as("downloadContract");
});

Cypress.Commands.add("mockContractEdit", () => {
  cy.intercept("PUT", "/web/api/v0/studies/*/contracts/*", {
    statusCode: 204,
  }).as("editContract");
});

// Project fixture commands
Cypress.Commands.add("mockProjectsEmpty", () => {
  cy.intercept("GET", "/web/api/v0/projects?limit=100&offset=0", {
    fixture: "projects-empty.json",
  }).as("getProjectsEmpty");
});

Cypress.Commands.add("mockStudiesWithApprovedStudy", () => {
  cy.intercept("GET", "/web/api/v0/studies*", {
    fixture: "studies-with-approved-study.json",
  }).as("getStudiesWithApproved");
});

Cypress.Commands.add("mockEnvironmentsTre", () => {
  cy.intercept("GET", "/web/api/v0/environments", {
    fixture: "environments-tre.json",
  }).as("getEnvironments");
});

Cypress.Commands.add("becomeApprovedResearcher", () => {
  cy.intercept("GET", "/web/api/v0/profile").as("getChosenName");
  cy.intercept("GET", "/web/api/v0/profile/agreements").as("getAgreements");
  cy.intercept("GET", "/web/api/v0/profile/training").as("getTraining");
  cy.visit("/profile");
  cy.waitForProfileData();

  cy.contains("Loading your profile").should("not.exist");

  // wait for the page to reach its final rendered state before running the rest of the tests
  cy.get("body").should(($body) => {
    const hasSteps = $body.find("[aria-label='Profile setup progress']").length > 0;
    const alreadyComplete = $body.text().includes("Verify another certificate");
    expect(hasSteps || alreadyComplete, "profile page to have finished rendering").to.be.true;
  });

  // user fills in the chosen name form if it is present, and submits it
  cy.get("body").then(($body) => {
    if ($body.find("[data-cy='chosen-name-form']").length > 0) {
      cy.get("[data-cy='chosen-name-form'] input").type("Tom Young");
      cy.get("[data-cy='chosen-name-form'] button[type='submit']").click();
      cy.get("[data-cy='chosen-name-form']").should("not.exist");
    }
  });

  cy.wait("@getAgreements").then((interception) => {
    const alreadyAgreed = interception.response?.body?.confirmed_agreements?.some(
      (agreement: { agreement_type: string }) => agreement.agreement_type === "approved-researcher"
    );
    if (!alreadyAgreed) {
      cy.get("[data-cy='agreement-agree']").click();
      cy.get("[data-cy='agreement-agree']").should("not.exist");
    }
  });

  // user uploads the training certificate if it is present, and submits it
  cy.get("body").then(($body) => {
    if ($body.find("[data-cy='training-certificate']").length > 0) {
      cy.get("input[type=file]").selectFile("cypress/fixtures/valid_nhsd_certificate.pdf", { force: true });
      cy.get("[data-cy='training-certificate-submit']").click();
    }
  });

  cy.contains("Verify another certificate", { timeout: 15000 }).should("exist");
});

Cypress.Commands.add("createStudyForReview", (studyTitle: string, assetTitle: string) => {
  cy.visit("/studies");

  // Create a study
  cy.get('[data-cy="create-study-button"]').click();
  cy.get('[name="title"]').type(studyTitle);
  cy.get('[name="description"]').type("Test study");
  cy.get('[name="dataControllerOrganisation"]').type("UCL");
  cy.get('[data-cy="next"]').click();
  cy.get('[data-cy="next"]').click();
  cy.get("button[type='submit']").click();

  cy.contains(studyTitle).click();
  cy.get('[data-cy="agreement-agree"]').click();

  // add an asset to complete setup
  cy.get('[data-cy="add-asset-button"]').click({ force: true });
  cy.get("input#title").type(assetTitle);
  cy.get('[name="description"]').type("Unknown");
  cy.get('[name="classification_impact"]').select("public");
  cy.get('[name="format"]').select("electronic");
  cy.get("input[name='has_expiry_date'][value='true']").check({ force: true });
  cy.get('[name="expires_at"]').type("2022-01-01");
  cy.get('[data-cy="create-asset-form"] input[value="arc_tre"]').check();
  cy.get("input[name='requires_contract'][value='false']").check({ force: true });
  cy.get("input[name='has_dspt'][value='false']").check({ force: true });
  cy.get("input[name='stored_outside_uk_eea'][value='false']").check({ force: true });
  cy.get('[name="status"]').select("active");
  cy.get("button[type='submit']").click();

  cy.get('[data-cy="study-ready-for-review-button"]').click();
  cy.get('[data-cy="study-affirmation-confirm-checkbox"]').check();
  return cy.get('[data-cy="study-affirmation-confirm-button"]').click();
});
