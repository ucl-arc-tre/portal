beforeEach(() => {
  cy.clearCookies();
  cy.clearLocalStorage();
});

describe("Sensitive REDCap project creation end-to-end", () => {
  const studyTitle = `study-redcap-project-${Date.now()}`;
  const assetTitle = `asset-redcap-project-${Date.now()}`;
  const projectTitle = `rc${Date.now()}`.slice(-14);
  const treProjectTitle = `tre${Date.now().toString().slice(-11)}`;
  let treProjectId: string;
  const projectDescription = "Test Sensitive REDCap project";

  it("staff member should create a study", () => {
    cy.loginAsStaff();
    cy.becomeApprovedResearcher();
    cy.createStudyForReview(studyTitle, assetTitle);
  });

  it("ig ops staff should approve the study", () => {
    cy.loginAsIGOps();
    cy.becomeApprovedResearcher();

    cy.visit("/studies");
    cy.get('button[data-cy="all"]').click();
    cy.get('[data-testid="ucl-uikit-search"]').type(`title:${studyTitle}`);
    cy.get('[data-testid="ucl-uikit-search-search-btn"]').click();
    cy.contains(studyTitle).click();
    cy.get('[data-cy="study-approve-button"]').click();
  });

  it("staff member should create a TRE project", () => {
    cy.loginAsStaff();

    cy.intercept("POST", "/web/api/v0/projects/tre").as("createTreProject");
    cy.visit("/projects");
    cy.get('[data-cy="create-project-button"]').click();
    cy.get('[name="studyId"]').select(studyTitle);
    cy.get('[name="environmentId"]').select("ARC Trusted Research Environment (Tier 3)");
    cy.get('[name="name"]').type(treProjectTitle);
    cy.get('[data-cy="next-form-page-button"]').click();
    cy.get('[name="tre.numRequiredEgressApprovals"]').check("1", { force: true });
    cy.get('[name="tre.externalEncryptionEnabled"]').check("false", { force: true });
    cy.get('[name="tre.airlockExternalDataEnabled"]').check("false", { force: true });
    cy.get('[name="tre.airlockSSHWhitelistEnabled"]').check("false", { force: true });
    cy.get('[data-cy="submit-project-button"]').click();

    cy.wait("@createTreProject").its("response.statusCode").should("equal", 201);
    cy.contains(treProjectTitle).should("be.visible");
  });

  // The app must be built with NEXT_PUBLIC_ENABLE_REDCAP_PROJECTS=true.
  it("staff member should create a REDCap project linked to the TRE project", () => {
    cy.loginAsStaff();

    cy.intercept("POST", "/web/api/v0/projects/sensitiveredcap").as("createRedcapProject");
    cy.visit("/projects");
    cy.get('[data-cy="create-project-button"]').click();
    cy.get('[name="studyId"]').select(studyTitle);
    cy.get('[name="environmentId"]').select("Sensitive REDCap (Tier 3)");
    cy.get('[name="name"]').type(projectTitle);
    cy.get('[data-cy="next-form-page-button"]').click();
    cy.get('[name="description"]').type(projectDescription);
    cy.contains("label", treProjectTitle).click();
    cy.contains("label", treProjectTitle)
      .find('input[name="sensitiveRedcap.projectTreIds"]')
      .should("be.checked")
      .invoke("val")
      .then((value) => {
        expect(value).to.be.a("string").and.not.be.empty;
        treProjectId = value as string;
      });
    cy.get('[data-cy="submit-project-button"]').click();

    cy.wait("@createRedcapProject").then(({ request, response }) => {
      expect(response?.statusCode).to.equal(204);
      expect(request.body).to.include({ name: projectTitle, description: projectDescription });
      expect(request.body.project_tre_ids).to.deep.equal([treProjectId]);
      expect(request.body.project_dsh_ids).to.deep.equal([]);
    });
  });

  it("staff member should be able to see the REDCap project once created", () => {
    cy.loginAsStaff();

    cy.visit("/projects");
    cy.contains(projectTitle).should("be.visible").click();
    cy.contains(projectDescription).should("be.visible");
    cy.contains("Sensitive REDCap").should("be.visible");
    cy.contains("Linked TRE Projects").should("be.visible");
    cy.contains("a", treProjectTitle) // link to TRE project should exist
      .should("be.visible")
      .and("have.attr", "href")
      .and("include", `projectId=${treProjectId}`);
    cy.contains("Linked DSH Projects").should("be.visible");
  });

  it("staff member should be able to edit the REDCap project's description", () => {
    const updatedDescription = "Updated Sensitive REDCap project description";
    cy.loginAsStaff();

    cy.intercept("PUT", "/web/api/v0/projects/sensitiveredcap/*").as("updateRedcapProject");
    cy.visit("/projects");
    cy.contains(projectTitle).should("be.visible").click();
    cy.contains("button", "Edit Project").click();
    cy.get('[data-cy="next-form-page-button"]').click();
    cy.get('[name="description"]').should("have.value", projectDescription).clear().type(updatedDescription);
    cy.get('[data-cy="submit-project-button"]').click();

    cy.wait("@updateRedcapProject").then(({ request, response }) => {
      expect(response?.statusCode).to.equal(204);
      expect(request.body.description).to.equal(updatedDescription);
      expect(request.body.project_tre_ids).to.deep.equal([treProjectId]);
    });
    cy.contains(updatedDescription).should("be.visible");
    cy.reload();
    cy.contains(updatedDescription).should("be.visible");
    cy.contains("a", treProjectTitle).should("be.visible");
  });

  it("staff member should see the REDCap project as incomplete with a create button", () => {
    cy.loginAsStaff();

    cy.visit("/projects");
    cy.contains(projectTitle).should("be.visible").click();
    cy.get('[data-cy="status-badge"]').should("contain.text", "incomplete");
    cy.get('[data-cy="create-redcap-project-button"]').should("be.visible");
    cy.contains("REDCap Project ID").should("not.exist");
  });

  // The create call is stubbed so these UI tests don't depend on whether the backend has a REDCap
  // configured. The unstubbed flow is tested against the dev fake REDCap.
  it("failed REDCap creation should show an error and allow retrying", () => {
    cy.loginAsStaff();

    cy.intercept("POST", "/web/api/v0/projects/sensitiveredcap/*/create", { statusCode: 500 }).as("createInRedcap");
    cy.visit("/projects");
    cy.contains(projectTitle).should("be.visible").click();
    cy.get('[data-cy="create-redcap-project-button"]').click();
    cy.get('[data-cy="create-redcap-project-dialog"]').should("be.visible");
    cy.get('[data-cy="confirm-create-redcap-project-button"]').click();

    cy.wait("@createInRedcap");
    cy.get('[data-cy="redcap-create-error"]').should("be.visible");
    cy.get('[data-cy="status-badge"]').should("contain.text", "incomplete");
    cy.get('[data-cy="create-redcap-project-button"]').should("be.visible");
  });

  it("successful REDCap creation should show the project as deployed with its REDCap project ID", () => {
    const redcapProjectId = 4242;
    cy.loginAsStaff();

    cy.visit("/projects");
    cy.contains(projectTitle).should("be.visible").click();

    cy.intercept("POST", "/web/api/v0/projects/sensitiveredcap/*/create", { statusCode: 200, body: {} }).as(
      "createInRedcap"
    );
    // Simulate the backend state after a successful creation
    cy.intercept("GET", "/web/api/v0/projects/sensitiveredcap/*", (req) => {
      req.continue((res) => {
        res.body = { ...res.body, status: "deployed", redcap_project_id: redcapProjectId };
      });
    }).as("getRedcapProject");
    cy.get('[data-cy="create-redcap-project-button"]').click();
    cy.get('[data-cy="confirm-create-redcap-project-button"]').click();

    cy.wait("@createInRedcap");
    cy.wait("@getRedcapProject");
    cy.get('[data-cy="status-badge"]').should("contain.text", "deployed");
    cy.contains("REDCap Project ID").should("be.visible");
    cy.contains(String(redcapProjectId)).should("be.visible");
    cy.get('[data-cy="create-redcap-project-button"]').should("not.exist");
    cy.contains("button", "Edit Project").should("be.visible");
  });
});
