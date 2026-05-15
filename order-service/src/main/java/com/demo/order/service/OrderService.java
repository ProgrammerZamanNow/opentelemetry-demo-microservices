package com.demo.order.service;

import com.demo.order.client.PaymentClient;
import com.demo.order.client.ProductClient;
import com.demo.order.dto.CreateOrderRequest;
import com.demo.order.dto.PaymentDto;
import com.demo.order.dto.ProductDto;
import com.demo.order.entity.Order;
import com.demo.order.repository.OrderRepository;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

import java.math.BigDecimal;

@Service
public class OrderService {

    private static final Logger log = LoggerFactory.getLogger(OrderService.class);

    private final OrderRepository repository;
    private final ProductClient productClient;
    private final PaymentClient paymentClient;

    public OrderService(OrderRepository repository,
                        ProductClient productClient,
                        PaymentClient paymentClient) {
        this.repository = repository;
        this.productClient = productClient;
        this.paymentClient = paymentClient;
    }

    @Transactional
    public Order createOrder(CreateOrderRequest request) {
        ProductDto product = productClient.getProduct(request.productId());
        if (product == null) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Product not found");
        }
        if (product.stock() < request.quantity()) {
            throw new ResponseStatusException(HttpStatus.CONFLICT, "Insufficient stock");
        }

        BigDecimal total = product.price().multiply(BigDecimal.valueOf(request.quantity()));

        Order order = new Order();
        order.setCustomer(request.customer());
        order.setProductId(request.productId());
        order.setQuantity(request.quantity());
        order.setTotalAmount(total);
        order.setStatus("PENDING");
        Order saved = repository.save(order);

        productClient.reserveStock(request.productId(), request.quantity());

        PaymentDto payment = paymentClient.charge(
                saved.getId(),
                request.customer(),
                total,
                request.paymentMethod()
        );

        saved.setPaymentId(payment.id());
        saved.setStatus("SUCCESS".equalsIgnoreCase(payment.status()) ? "PAID" : "PAYMENT_FAILED");

        log.info("Order {} -> status={} payment={}", saved.getId(), saved.getStatus(), payment.id());
        return repository.save(saved);
    }

    public Order get(Long id) {
        return repository.findById(id)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Order not found"));
    }
}
