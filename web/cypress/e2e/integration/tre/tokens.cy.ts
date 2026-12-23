beforeEach(() => {
  cy.clearCookies();
  cy.clearLocalStorage();
});

describe("Create use and delete TRE API tokens end-to-end", () => {
  const tokenName = `test-tre-${Date.now()}`;
  let tokenValue = "";

  it("tre ops should become an approved researcher", () => {
    cy.loginAsTREOps();
    cy.becomeApprovedResearcher();
  });

  it("tre ops should be able to create TRE API token", () => {
    cy.loginAsTREOps();
    cy.visit("/profile");
    cy.get('[data-cy="tokens-tre"]').within(() => {
      cy.get('[data-cy="create-token-button"]').click();
      cy.get('[data-cy="create-token-form"]').should("be.visible");
      cy.get('[name="name"]').type(tokenName);
      cy.get('button[aria-disabled="false"][type="submit"]').click();
      cy.get('[data-cy="token-value"]').then(($div) => {
        tokenValue = $div.text();
      });
    });
  });

  it("without a token should not be able to use the TRE API", () => {
    cy.request({
      method: "GET",
      url: "/tre/api/v0/ping",
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(406);
    });
    cy.request({
      method: "GET",
      url: "/tre/api/v0/ping",
      headers: {
        authorization: `Bearer blah`,
      },
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(401);
    });
  });

  it("anyone should be able to use the token", () => {
    cy.wait(100); // for the token to become active
    const headers = {
      authorization: `Bearer ${tokenValue}`,
    };
    cy.request({
      method: "GET",
      url: "/tre/api/v0/ping",
      headers: headers,
    }).then((response) => {
      expect(response.body).to.have.property("message", "pong");
    });

    cy.env(["botTREUsername"]).then(({ botTREUsername }) => {
      cy.request({
        method: "GET",
        url: `/tre/api/v0/user-status?username=${encodeURI(botTREUsername)}`,
        headers: headers,
      }).should("be.ok");
    });

    // TRE token should not give access to REDCap API
    cy.request({
      method: "GET",
      url: "/tre/api/v0/sensitiveredcap/access",
      headers: headers,
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.equal(401);
    });
  });

  it("tre ops should be able to revoke the token", () => {
    cy.loginAsTREOps();
    cy.visit("/profile");
    cy.get('[data-cy="tokens-tre"]').within(() => {
      cy.contains("tr", tokenName).should("contain", "Full");
      cy.get(`button[aria-label="Delete ${tokenName}"]`).click();
    });
    cy.contains("TRE API Tokens").should("exist");
    cy.wait(100); //  for the token to be deleted
  });

  it("the token should now return an unauthed", () => {
    const headers = {
      authorization: `Bearer ${tokenValue}`,
    };
    cy.request({
      method: "GET",
      url: "/tre/api/v0/ping",
      headers: headers,
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(401);
    });
  });
});

describe("Create use and delete REDCap access TRE API tokens end-to-end", () => {
  const tokenName = `test-redcap-${Date.now()}`;
  let tokenValue = "";

  it("tre ops should become an approved researcher", () => {
    cy.loginAsTREOps();
    cy.becomeApprovedResearcher();
  });

  it("tre ops should be able to create a REDCap access TRE API token", () => {
    cy.loginAsTREOps();
    cy.visit("/profile");
    cy.get('[data-cy="tokens-tre"]').within(() => {
      cy.get('[data-cy="create-token-button"]').click();
      cy.get('[data-cy="create-token-form"]').should("be.visible");
      cy.get('[name="name"]').type(tokenName);
      cy.get('[name="access"]').select("sensitiveredcap");
      cy.get('button[aria-disabled="false"][type="submit"]').click();
      cy.get('[data-cy="token-value"]').then(($div) => {
        tokenValue = $div.text();
      });
    });
  });

  it("without a token should not be able to get the REDCap access list", () => {
    cy.request({
      method: "GET",
      url: "/tre/api/v0/sensitiveredcap/access",
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(406);
    });
    cy.request({
      method: "GET",
      url: "/tre/api/v0/sensitiveredcap/access",
      headers: {
        authorization: `Bearer blah`,
      },
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(401);
    });
  });

  it("the token should be able to get the REDCap access list", () => {
    cy.wait(100); // for the token to become active
    cy.request({
      method: "GET",
      url: "/tre/api/v0/sensitiveredcap/access",
      headers: { authorization: `Bearer ${tokenValue}` },
    }).then((response) => {
      expect(response.status).to.equal(200);

      expect(response.headers)
        .to.have.property("etag")
        .that.matches(/^W\/"[0-9a-f]{64}"$/);
      expect(response.headers).to.have.property("cache-control", "no-cache");

      // body shape (list may be empty)
      expect(response.body.generated_at).to.be.a("string");
      expect(Date.parse(response.body.generated_at)).to.not.be.NaN;
      expect(response.body.projects).to.be.an("array");
      for (const project of response.body.projects) {
        expect(project.name).to.be.a("string");
        expect(project.redcap_project_ids).to.be.an("array");
        project.redcap_project_ids.forEach((id: unknown) => expect(id).to.be.a("number"));
      }

      // unchanged list should return 304 and no body
      const etag = response.headers.etag as string;
      cy.request({
        method: "GET",
        url: "/tre/api/v0/sensitiveredcap/access",
        headers: { authorization: `Bearer ${tokenValue}`, "if-none-match": etag },
      }).then((notModified) => {
        expect(notModified.status).to.equal(304);
        expect(notModified.headers.etag).to.equal(etag);
        expect(notModified.body).to.be.empty;
      });
    });
  });

  it("the token should not be able to use the rest of the TRE API", () => {
    cy.request({
      method: "GET",
      url: "/tre/api/v0/ping",
      headers: { authorization: `Bearer ${tokenValue}` },
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.equal(401);
    });
  });

  it("tre ops should be able to revoke the token", () => {
    cy.loginAsTREOps();
    cy.visit("/profile");
    cy.get('[data-cy="tokens-tre"]').within(() => {
      cy.contains("tr", tokenName).should("contain", "REDCap access list only");
      cy.get(`button[aria-label="Delete ${tokenName}"]`).click();
    });
    cy.contains("TRE API Tokens").should("exist");
    cy.wait(100); //  for the token to be deleted
  });

  it("the revoked token should be rejected", () => {
    cy.request({
      method: "GET",
      url: "/tre/api/v0/sensitiveredcap/access",
      headers: { authorization: `Bearer ${tokenValue}` },
      failOnStatusCode: false,
    }).then((response) => {
      expect(response.status).to.be.equal(401);
    });
  });
});
