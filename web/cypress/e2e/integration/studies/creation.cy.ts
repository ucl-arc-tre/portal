beforeEach(() => {
  cy.clearCookies();
  cy.clearLocalStorage();
});

describe("Study creation end-to-end", () => {
  const studyTitle = `study-${Date.now()}`;
  const assetTitle = `asset-${Date.now()}`;
  const contractTitle = `contract-${Date.now()}`;

  it("staff should become an approved researcher", () => {
    cy.loginAsStaff();
    cy.becomeApprovedResearcher();
  });

  it("ig ops staff should become an approved researcher", () => {
    cy.loginAsIGOps();
    cy.becomeApprovedResearcher();
  });

  it("ig admin should become an approved researcher", () => {
    cy.loginAsIGAdmin();
    cy.becomeApprovedResearcher();
  });

  it("study admin should become an approved researcher", () => {
    cy.loginAsAdmin();
    cy.becomeApprovedResearcher();
  });

  it("staff should successfully create a study", () => {
    cy.loginAsStaff();

    // Visit page and wait for initial load
    cy.visit("/studies");

    cy.get('[data-cy="create-study-button"]').click();
    cy.get('[name="title"]').type(studyTitle);
    cy.get('[name="description"]').type("Test study");
    cy.get('[name="dataControllerOrganisation"]').type("UCL");
    cy.get('[data-cy="next"]').click();
    cy.get('[data-cy="next"]').click();
    cy.get("button[type='submit']").click();

    cy.contains(studyTitle).click();
    cy.get('[data-cy="agreement-agree"]').click();

    // step 2: add an asset to complete setup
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

    // setup complete — tabs now visible, edit study to add then remove an admin
    cy.contains("Incomplete").should("be.visible");
    cy.env(["botAdminUsername"]).then(({ botAdminUsername }) => {
      cy.get('[data-cy="edit-study-button"]').click();
      cy.get('[data-cy="user-lookup"]').type(botAdminUsername);
      cy.get('button[data-cy="user-lookup-submit"]').click();
      cy.get(`[data-id="${botAdminUsername}"] [data-cy="add-user-to-selection"]`).click();
      cy.get('[data-cy="next"]').click();
      cy.get('[data-cy="next"]').click();
      cy.get("button[type='submit']").contains("Update Study").click();
      cy.contains("Update Study").should("not.exist");
      cy.contains("Edit Study").should("exist");
      cy.contains(botAdminUsername).should("exist");

      cy.contains("The following administrators have not yet agreed to the study agreement:").should("be.visible");
      cy.contains(botAdminUsername).should("be.visible");
    });
  });

  it("dsh ops should become an approved researcher and be able to see the study", () => {
    cy.loginAsDSHOps();
    cy.becomeApprovedResearcher();
    cy.visit("/studies");
    cy.get('[data-testid="ucl-uikit-search"]').type(studyTitle);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains(studyTitle).click();
    cy.contains("Owner: ").should("be.visible"); // summary page should have the owner detailed
    cy.contains(studyTitle).should("be.visible");
  });

  it("ig admin should be able to edit the study", () => {
    cy.loginAsIGAdmin();

    cy.visit("/studies");
    cy.get('button[data-cy="all"]').click();
    cy.get('[data-testid="ucl-uikit-search"]').type(studyTitle);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains(studyTitle).click();

    cy.get('[data-cy="edit-study-button"]').click();
    cy.get('[name="description"]').clear().type("IG admin edited description", { force: true });
    cy.get('[data-cy="next"]').click();
    cy.get('[data-cy="next"]').click();
    cy.get("button[type='submit']").click();

    cy.contains("IG admin edited description").should("exist");
  });

  it("ig ops should not be able to edit the study", () => {
    cy.loginAsIGOps();

    cy.visit("/studies");
    cy.get('button[data-cy="all"]').click();
    cy.get('[data-testid="ucl-uikit-search"]').type(studyTitle);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains(studyTitle).click();

    cy.get('[data-cy="edit-study-button"]').should("not.exist");
  });

  it("admin should be able to agree to the study administrator agreement", () => {
    cy.loginAsAdmin();
    cy.becomeApprovedResearcher();

    cy.visit("/studies");
    cy.contains(studyTitle).click();
    cy.get('[data-cy="agreement-agree"]').click();
    cy.get('[data-cy="study-details"]').should("be.visible");
  });

  it("should be able to remove admin and request for review", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();

    // remove added study admin
    cy.get('[data-cy="edit-study-button"]').click();
    cy.get('[data-cy="remove-user-from-selection"]').click();
    cy.get('[data-cy="next"]').click();
    cy.get('[data-cy="next"]').click();
    cy.get("button[type='submit']").click();

    // mark as ready for review
    cy.get('[data-cy="study-ready-for-review-button"]').click();
    cy.get('[data-cy="study-affirmation-confirm-checkbox"]').check();
    cy.get('[data-cy="study-affirmation-confirm-button"]').click();

    cy.contains("Case ref").should("exist");
    cy.contains("Last signed off").should("exist");
  });

  it("owner should see an empty projects tab linking to the projects page", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();
    cy.get('button[data-cy="projects"]').click();

    cy.contains("No Projects have been created for this Study yet.").should("be.visible");
  });

  it("owner should be able to edit an asset", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();
    cy.get('button[data-cy="assets"]').click();

    cy.contains(assetTitle).click();

    cy.get('[data-cy="asset-edit"]').click();
    cy.get("input#title").clear({ force: true }).type(`${assetTitle} edited`, { force: true });
    cy.get("button[type='submit']").click();

    cy.contains(`${assetTitle} edited`).should("be.visible");
  });

  it("owner should be able to delete an asset", () => {
    const deleteAssetTitle = `asset-to-delete-${Date.now()}`;
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();
    cy.get('button[data-cy="assets"]').click();

    cy.get('[data-cy="add-asset-button"]').click({ force: true });
    cy.get("input#title").type(deleteAssetTitle);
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

    cy.contains(deleteAssetTitle).click();

    cy.get('[data-cy="asset-delete"]').click();
    cy.contains("Delete Asset").should("be.visible");
    cy.get('[data-cy="confirm-delete"]').click();

    cy.url().should("include", "/studies/manage");
    cy.get('button[data-cy="assets"]').click();
    cy.contains(deleteAssetTitle).should("not.exist");
  });

  it("owner should be able to add and edit contracts", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();
    cy.get('button[data-cy="contracts"]').click();

    cy.get('[data-cy="add-contract"]').click();
    cy.get('[name="title"]').type(contractTitle);
    cy.get('[name="thirdPartyName"]').type("other");
    cy.get('[name="status"]').select("active");
    cy.get("input[name='startDate']").type("2024-01-01");
    cy.get("input[name='expiryDate']").type("2025-12-31");

    cy.fixture("valid_nhsd_certificate.pdf", "base64").then((fileContent) => {
      cy.get("input[type='file']").selectFile(
        {
          contents: Cypress.Buffer.from(fileContent, "base64"),
          fileName: "sample-contract.pdf",
          mimeType: "application/pdf",
        },
        { force: true }
      );
    });

    cy.get("button[type='submit']").click();

    cy.contains(contractTitle).click();
    cy.get('[data-cy="contract-edit"]').click();
    cy.get('[name="title"]').type("Test contract edited");
    cy.get('[data-cy="add-asset"]').click();
    cy.get('[name="assets.0.value"]').select(0);
    cy.get("button[type='submit']").click();

    cy.contains("Test contract edited").should("be.visible");

    cy.get('[data-cy="contract-object-download-button"]').click();
    cy.get('[data-cy="contract-object-delete-button"]').click();
    cy.contains("Delete File").should("be.visible");
    cy.get('[data-cy="confirm-delete"]').click();
    cy.get('[data-cy="contract-object-delete-button"]').should("not.exist");
  });

  it("owner should be able to delete a contract", () => {
    const deleteContractTitle = `contract-to-delete-${Date.now()}`;
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();
    cy.get('button[data-cy="contracts"]').click();

    cy.get('[data-cy="add-contract"]').click();
    cy.get('[name="title"]').type(deleteContractTitle);
    cy.get('[name="thirdPartyName"]').type("Third Party");
    cy.get('[name="status"]').select("active");
    cy.get("input[name='startDate']").type("2024-01-01");
    cy.get("input[name='expiryDate']").type("2025-12-31");
    cy.fixture("valid_nhsd_certificate.pdf", "base64").then((fileContent) => {
      cy.get("input[type='file']").selectFile(
        {
          contents: Cypress.Buffer.from(fileContent, "base64"),
          fileName: "sample-contract.pdf",
          mimeType: "application/pdf",
        },
        { force: true }
      );
    });
    cy.get("button[type='submit']").click();

    cy.contains(deleteContractTitle).click();
    cy.get('[data-cy="contract-delete"]').click();
    cy.contains("Delete Contract").should("be.visible");
    cy.contains("This operation cannot be undone.").should("be.visible");
    cy.get('[data-cy="confirm-delete"]').click();

    cy.url().should("include", "/studies/manage");
    cy.get('button[data-cy="contracts"]').click();
    cy.contains(deleteContractTitle).should("not.exist");
  });

  it("owner should be able to filter assets by expiry", () => {
    cy.loginAsStaff();
    cy.intercept("GET", "/web/api/v0/assets*").as("getAssets");

    cy.visit("/assets");
    cy.wait("@getAssets");

    // The asset expired on 2022-01-01
    cy.get('[data-testid="search-filter-expiry"] > button').click();
    cy.contains("button", "Expired").click();
    cy.wait("@getAssets").its("request.url").should("include", "expiry=expired");
    cy.location("search").should("include", "expiry=expired");
    cy.contains(`${assetTitle} edited`).should("be.visible");

    cy.contains("button", "Expiring within 90 days").click();
    cy.wait("@getAssets").its("request.url").should("include", "expiry=expiring");
    cy.contains(`${assetTitle} edited`).should("not.exist");
  });

  it("owner should be able to search and filter contracts by start date", () => {
    cy.loginAsStaff();
    cy.intercept("GET", "/web/api/v0/contracts*").as("getContracts");

    // Search is restored from the URL
    cy.visit(`/contracts?q=${contractTitle}`);
    cy.wait("@getContracts").its("request.url").should("include", `query=${contractTitle}`);
    cy.contains(contractTitle).should("be.visible");

    // The contract started on 2024-01-01, the date range is only applied on Apply
    cy.get('[data-testid="search-filter-date"] > button').click();
    cy.get("#search-filter-date-from").type("2025-01-01");
    cy.contains("button", "Apply").click();
    cy.wait("@getContracts").its("request.url").should("include", "date_from=2025-01-01");
    cy.contains(contractTitle).should("not.exist");
  });

  it("ig ops should be able to search for a study", () => {
    cy.loginAsIGOps();
    cy.visit("/studies");
    cy.get('button[data-cy="all"]').click();
    cy.get('[data-testid="ucl-uikit-search"]').type(`title:${studyTitle}`);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains("article", studyTitle).should("exist");

    // study was affirmed (marked ready for review) in an earlier test, so lifecycle status should be active
    cy.contains("article", studyTitle).within(() => {
      cy.get('[data-cy="study-lifecycle-badge"]').should("contain.text", "active");
    });
  });

  it("ig ops should be able to give feedback", () => {
    cy.loginAsIGOps();
    cy.visit("/studies");
    cy.get('button[data-cy="all"]').click();
    cy.get('[data-testid="ucl-uikit-search"]').type(`${studyTitle}`);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains(studyTitle).click();

    cy.get("#feedback").clear().type("Please add more detail");
    cy.contains("Request Changes").click();
    cy.contains("Updated successfully").should("be.visible");
  });

  it("ig ops should be able to approve a study", () => {
    cy.loginAsIGOps();
    cy.visit("/studies");
    cy.get('button[data-cy="all"]').click();
    cy.get('[data-testid="ucl-uikit-search"]').type(`${studyTitle}`);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains(studyTitle).click();
    cy.get('[data-cy="study-approve-button"]').click();
    cy.contains("Updated successfully").should("be.visible");
  });

  it("staff should see an approved study", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains("article", studyTitle).find('[data-cy="status-badge"]').should("contain.text", "Approved");

    cy.contains(studyTitle).click();
    cy.contains("Last signed off").should("exist");
  });

  it("staff should be linked to create projects", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();

    cy.get('button[data-cy="projects"]').click();
    cy.get('[data-cy="projects-page"]').click();
    cy.url().should("include", "/projects");
    cy.get('[data-cy="create-project-button"]').should("be.visible");
  });

  it("staff should see feedback history", () => {
    cy.loginAsStaff();

    cy.visit("/studies");
    cy.contains(studyTitle).click();

    cy.url().should("include", "/studies/manage");
    cy.get('[data-cy="study-title"]').should("be.visible").and("contain.text", studyTitle);
    cy.contains("This study has new feedback:").should("not.exist");
    cy.get('[data-cy="view-feedback-history-button"]').click();
    cy.get('[data-cy="study-feedback-history"]').within(() => {
      cy.contains("Updates Requested").should("be.visible");
      cy.contains("Please add more detail").should("be.visible");
    });
  });
});
