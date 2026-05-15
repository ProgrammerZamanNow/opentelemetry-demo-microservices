package com.demo.order.client;

import com.demo.order.dto.PaymentDto;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;

import java.math.BigDecimal;
import java.util.Map;

@Component
public class PaymentClient {

    private final RestClient client;

    public PaymentClient(RestClient.Builder builder,
                         @Value("${services.payment.base-url}") String baseUrl) {
        this.client = builder.baseUrl(baseUrl).build();
    }

    public PaymentDto charge(Long orderId, String customer, BigDecimal amount, String method) {
        return client.post()
                .uri("/payments")
                .contentType(MediaType.APPLICATION_JSON)
                .body(Map.of(
                        "order_id", orderId,
                        "customer", customer,
                        "amount", amount,
                        "method", method == null ? "CARD" : method
                ))
                .retrieve()
                .body(PaymentDto.class);
    }
}
