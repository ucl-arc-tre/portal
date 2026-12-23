beforeEach(() => {
  cy.clearCookies();
  cy.clearLocalStorage();
});

describe("Create use and delete DSH API tokens end-to-end", () => {
  const tokenName = `test-dsh-${Date.now()}`;
  let tokenValue = "";

  it("dsh ops should become an approved researcher", () => {
    cy.loginAsDSHOps();
    cy.becomeApprovedResearcher();
  });

  it("dsh ops should be able to create DSH API token", () => {
    cy.loginAsDSHOps();
    cy.visit("/profile");
    cy.get('[data-cy="tokens-dsh"]').within(() => {
      cy.get('[data-cy="create-token-button"]').click();
      cy.get('[data-cy="create-token-form"]').should("be.visible");
      cy.get('[name="name"]').type(tokenName);
      cy.get('button[aria-disabled="false"][type="submit"]').click();
      cy.get('[data-cy="token-value"]').then(($div) => {
        tokenValue = $div.text();
      });
    });
  });

  it("without a token should not be able to use the DSH API", () => {
    cy.request({
      method: "GET",
      url: "/dsh/api/v0/ping",
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(406);
    });
    cy.request({
      method: "GET",
      url: "/dsh/api/v0/ping",
      headers: {
        authorization: `Bearer blah`,
      },
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(401);
    });
  });

  it("anyone should be able to use the token", () => {
    const headers = {
      authorization: `Bearer ${tokenValue}`,
    };
    cy.request({
      method: "GET",
      url: "/dsh/api/v0/ping",
      headers: headers,
    }).then((response) => {
      expect(response.body).to.have.property("message", "pong");
    });

    cy.request({
      method: "GET",
      url: "/dsh/api/v0/approved-researchers",
      headers: headers,
    }).then((response) => {
      expect(response.body).to.have.include("username,agreed_at,training_expires");
    });

    cy.request({
      method: "GET",
      url: "/dsh/api/v0/approved-studies",
      headers: headers,
    }).then((response) => {
      expect(response.body).to.have.include("caseref,study_owner_username,study_admin_usernames");
    });
  });

  it("dsh should be able to revoke the token", () => {
    cy.loginAsDSHOps();
    cy.visit("/profile");
    cy.get(`button[aria-label="Delete ${tokenName}"]`).click();
    cy.contains("DSH API Tokens").should("exist");
    cy.wait(100); // wait for the token to be deleted
  });

  it("the token should now return an unauthed", () => {
    const headers = {
      authorization: `Bearer ${tokenValue}`,
    };
    cy.request({
      method: "GET",
      url: "/dsh/api/v0/ping",
      headers: headers,
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(401);
    });
  });
});
